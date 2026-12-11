import Foundation
import UIKit

extension DemoGateway {
    // MARK: - Demo Seed Data & Rich Assets

    func seed() {
        lock.lock()
        defer { lock.unlock() }

        let now = Date()
        func ago(minutes m: Double) -> Date { now.addingTimeInterval(-m * 60) }
        func isoAgo(minutes m: Double) -> String { Self.iso(ago(minutes: m)) }

        // MARK: Projects
        // Pure chat MUST use id="outside-of-project", name="Chat", workspaceUri="" so ProjectItem.isPureChat matches cleanly.
        projects = [
            Project(
                id: "outside-of-project",
                name: "Chat",
                alias: nil,
                workspaceUri: "",
                path: Self.t("新对话 · 不关联任何工作区", "新對話 · 未關聯任何工作區", "New Chat · No Workspace Attached", "新規チャット · ワークスペース未指定", "Yeni Sohbet · Çalışma Alanı Bağlı Değil", vi: "Trò chuyện mới · Không gắn dự án", ko: "새 채팅 · 워크스페이스 미연결", ptBR: "Novo Chat · Sem Workspace", ru: "Новый чат · Без проекта", es: "Nuevo chat · Sin workspace", de: "Neuer Chat · Kein Workspace", fr: "Nouveau chat · Sans espace", id: "Obrolan Baru · Tanpa Workspace", th: "แชทใหม่ · ไม่ผูก Workspace", it: "Nuova chat · Senza Workspace", pl: "Nowy czat · Bez Workspace", ar: "محادثة جديدة · بلا مساحة عمل", uk: "Новий чат · Без робочого простору", he: "צ'אט חדש · ללא סביבת עבודה", ms: "Sembang Baharu · Tanpa Ruang Kerja"),
                isWorkspace: false
            ),
            Project(
                id: "proj-multigravity",
                name: "antigravity-mobile",
                alias: "Multigravity",
                workspaceUri: "file:///Users/demo/Projects/antigravity-mobile",
                path: "/Users/demo/Projects/antigravity-mobile",
                isWorkspace: true
            ),
            Project(
                id: "proj-risk",
                name: "risk-engine",
                alias: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
                workspaceUri: "file:///Users/demo/Projects/risk-engine",
                path: "/Users/demo/Projects/risk-engine",
                isWorkspace: true
            ),
            Project(
                id: "proj-analytics",
                name: "data-analytics",
                alias: Self.t("数据分析台", "資料分析中心", "Analytics Hub", "データ分析ハブ", "Veri Analiz Merkezi", vi: "Trung tâm Phân tích", ko: "데이터 분석 허브", ptBR: "Central de Análise", ru: "Центр аналитики", es: "Centro de Análisis", de: "Analyse-Hub", fr: "Centre analytique", id: "Pusat Analitik", th: "ศูนย์วิเคราะห์ข้อมูล", it: "Hub analitico", pl: "Centrum analityczne", ar: "مركز التحليلات", uk: "Центр аналітики", he: "מרכז אנליטיקה", ms: "Hab Analitik"),
                workspaceUri: "file:///Users/demo/Projects/data-analytics",
                path: "/Users/demo/Projects/data-analytics",
                isWorkspace: true
            ),
            Project(
                id: "proj-deploy",
                name: "deploy-scripts",
                alias: Self.t("部署脚本", "部署腳本", "Deploy Scripts", "デプロイ管理", "Dağıtım Betikleri", vi: "Kịch bản Triển khai", ko: "배포 스크립트", ptBR: "Scripts de Deploy", ru: "Скрипты деплоя", es: "Scripts de despliegue", de: "Deploy-Skripte", fr: "Scripts de déploiement", id: "Skrip Deploy", th: "สคริปต์ดีพลอย", it: "Script di deploy", pl: "Skrypty wdrożenia", ar: "سكربتات النشر", uk: "Скрипти розгортання", he: "סקריפטי פריסה", ms: "Skrip Kerahan"),
                workspaceUri: "file:///Users/demo/Projects/deploy-scripts",
                path: "/Users/demo/Projects/deploy-scripts",
                isWorkspace: true
            )
        ]

        // MARK: Accounts & Quotas (Aligned with real Cockpit 5h / Weekly + independent Argon pool + banked resets)
        accounts = [
            QuotaAccount(
                id: "acc-ultra",
                email: "alex@antigravity.dev",
                name: "Alex · Ultra",
                tier: "ULTRA",
                claude5h: 84.6,
                claudeWeekly: 91.5,
                gemini5h: 76.4,
                geminiWeekly: 89.2,
                argon: 96.2,
                claude5hOffsetHours: 4.2,
                claudeWeeklyOffsetDays: 6.1,
                gemini5hOffsetHours: 3.8,
                geminiWeeklyOffsetDays: 5.6,
                bankedResets: [
                    DemoBankedReset(
                        resetId: "demo-reset-ultra-all",
                        displayLabel: Self.t("额度重置卡", "額度重設卡", "Quota Reset", "クォータリセット", "Kota Sıfırlama", vi: "Đặt lại hạn mức", ko: "할당량 초기화", ptBR: "Redefinir Cota", ru: "Сброс квоты", es: "Reiniciar cuota", de: "Kontingent-Reset", fr: "Réinitialisation quota", id: "Reset Kuota", th: "รีเซ็ตโควตา", it: "Reset quota", pl: "Reset limitu", ar: "إعادة ضبط الحصة", uk: "Скидання квоти", he: "איפוס מכסה", ms: "Tetapan Semula Kuota"),
                        expireOffsetDays: 14.0,
                        claimable: true,
                        ineligibleReason: nil,
                        remainingCount: 2,
                        bucketIds: ["gemini-5h", "gemini-weekly", "3p-5h", "3p-weekly"]
                    )
                ]
            ),
            QuotaAccount(
                id: "acc-pro",
                email: "alex-work@antigravity.dev",
                name: "Alex Work",
                tier: "PRO",
                claude5h: 41.8,
                claudeWeekly: 67.4,
                gemini5h: 54.2,
                geminiWeekly: 78.6,
                argon: 24.6,
                claude5hOffsetHours: 1.7,
                claudeWeeklyOffsetDays: 2.4,
                gemini5hOffsetHours: 2.4,
                geminiWeeklyOffsetDays: 3.2,
                bankedResets: [
                    DemoBankedReset(
                        resetId: "demo-reset-pro-all",
                        displayLabel: Self.t("额度重置卡", "額度重設卡", "Quota Reset", "クォータリセット", "Kota Sıfırlama", vi: "Đặt lại hạn mức", ko: "할당량 초기화", ptBR: "Redefinir Cota", ru: "Сброс квоты", es: "Reiniciar cuota", de: "Kontingent-Reset", fr: "Réinitialisation quota", id: "Reset Kuota", th: "รีเซ็ตโควตา", it: "Reset quota", pl: "Reset limitu", ar: "إعادة ضبط الحصة", uk: "Скидання квоти", he: "איפוס מכסה", ms: "Tetapan Semula Kuota"),
                        expireOffsetDays: 9.0,
                        claimable: false,
                        ineligibleReason: "USAGE_BELOW_THRESHOLD",
                        remainingCount: 1,
                        bucketIds: ["gemini-5h", "gemini-weekly", "3p-5h", "3p-weekly"]
                    )
                ]
            ),
            QuotaAccount(
                id: "acc-free",
                email: "alex-lab@antigravity.dev",
                name: "Alex Lab",
                tier: "FREE",
                claude5h: 18.0,
                claudeWeekly: 22.0,
                gemini5h: 31.0,
                geminiWeekly: 38.5,
                argon: nil,
                claude5hOffsetHours: 0.7,
                claudeWeeklyOffsetDays: 1.2,
                gemini5hOffsetHours: 0.9,
                geminiWeeklyOffsetDays: 1.5
            )
        ]
        activeAccountId = "acc-ultra"
        globalPermissionMode = "default"
        cascadePermissionOverrides = [
            "demo-0017-cmd-approval": "strict",
            "demo-0013-wf-approval": "strict",
            "demo-0011-workflow": "auto",
            "demo-0012-swarm": "auto"
        ]

        // MARK: Demo Files (PDF, CSV, Markdown, Charts, Invoices, Plan, Jupyter Notebook)
        func registerFile(path: String, name: String, data: Data) {
            let id = Self.fileID(for: data)
            files[path] = StoredFile(id: id, name: name, data: data, path: path)
        }

        let csvData = Data(Self.salesCSV.utf8)
        let notesData = Data(Self.meetingNotes.utf8)
        let planData = Data(Self.planMarkdown.utf8)
        let chartData = Self.salesChartPNG()
        let invoiceCoffeeData = Self.invoiceJPEG(
            title: Self.t("电子发票（餐饮服务）", "電子發票（餐飲服務）", "Electronic Receipt · Cafe", "電子領収書（カフェ飲食）", "E-Arşiv Fişi · Kafe"),
            shop: Self.t("星河精品咖啡（北京国贸店）", "星河精品咖啡（台北信義店）", "Starburst Specialty Coffee · Downtown", "スターバースト珈琲 渋谷スクランブル店", "Starburst Nitelikli Kahve · Kadıköy"),
            items: [
                (Self.t("手冲埃塞俄比亚 × 2", "手沖衣索比亞 × 2", "Pour-over Ethiopia × 2", "ハンドドリップ エチオピア × 2", "Pour-over Etiyopya × 2"), Self.t("¥76.00", "NT$360", "$11.00", "¥1,320", "380 ₺")),
                (Self.t("燕麦拿铁（大杯）× 1", "燕麥奶拿鐵（大杯）× 1", "Oat Milk Latte (L) × 1", "オーツミルクラテ (L) × 1", "Yulaf Sütlü Latte (L) × 1"), Self.t("¥38.00", "NT$175", "$5.50", "¥680", "195 ₺")),
                (Self.t("牛角可颂套餐 × 1", "可頌早午餐套餐 × 1", "Croissant Combo × 1", "クロワッサンセット × 1", "Kruvasan Menü × 1"), Self.t("¥44.00", "NT$215", "$6.50", "¥850", "225 ₺"))
            ],
            total: Self.t("¥158.00", "NT$750", "$23.00", "¥2,850", "800 ₺"),
            no: "NO.20261108-88412"
        )
        let invoiceTaxiData = Self.invoiceJPEG(
            title: Self.t("北京出租车电子客运发票", "計程車電子乘車收據", "Airport Transit E-Receipt", "空港タクシー電子領収書", "Havalimanı Taksi E-Fişi"),
            shop: Self.t("京B·82716 首都机场 → 国贸CBD", "TDE-8271 桃園機場 → 信義區", "Cab #82716 · SFO Terminal 2 → SoMa", "品川 500 あ 8271 · 羽田空港T2 → 渋谷", "34 TDE 827 · İGA → Levent"),
            items: [
                (Self.t("里程 28.4 km（含高速费）", "里程 42.6 km（含國道通行費）", "Distance 17.6 mi (incl. bridge toll)", "走行距離 21.4 km（首都高料金含む）", "Mesafe 38,4 km (otoyol dahil)"), Self.t("¥102.00", "NT$1,280", "$46.50", "¥7,800", "1.280 ₺")),
                (Self.t("夜间服务加收", "夜間加成費用", "Late-night airport surcharge", "深夜早朝割増", "Gece tarifesi farkı"), Self.t("¥14.00", "NT$70", "$4.50", "¥1,200", "170 ₺"))
            ],
            total: Self.t("¥116.00", "NT$1,350", "$51.00", "¥9,000", "1.450 ₺"),
            no: "NO.20261108-51904"
        )
        let pdfData = Self.reportPDF(chartPNG: chartData)
        let notebookData = Data(Self.notebookJSON.utf8)

        registerFile(path: "/Users/demo/Documents/销售数据.csv", name: "销售数据.csv", data: csvData)
        registerFile(path: "/Users/demo/Documents/銷售資料.csv", name: "銷售資料.csv", data: csvData)
        registerFile(path: "/Users/demo/Documents/sales_q3.csv", name: "sales_q3.csv", data: csvData)
        registerFile(path: "/Users/demo/Documents/会议纪要.md", name: "会议纪要.md", data: notesData)
        registerFile(path: "/Users/demo/Documents/會議紀錄.md", name: "會議紀錄.md", data: notesData)
        registerFile(path: "/Users/demo/Documents/meeting_notes.md", name: "meeting_notes.md", data: notesData)
        registerFile(path: "/Users/demo/Documents/sales_chart.png", name: "sales_chart.png", data: chartData)
        registerFile(path: "/Users/demo/Documents/三季度销售报告.pdf", name: "三季度销售报告.pdf", data: pdfData)
        registerFile(path: "/Users/demo/Documents/第三季銷售報告.pdf", name: "第三季銷售報告.pdf", data: pdfData)
        registerFile(path: "/Users/demo/Documents/q3_sales_report.pdf", name: "q3_sales_report.pdf", data: pdfData)
        registerFile(path: "/Users/demo/Documents/invoice_coffee.jpg", name: "invoice_coffee.jpg", data: invoiceCoffeeData)
        registerFile(path: "/Users/demo/Documents/invoice_taxi.jpg", name: "invoice_taxi.jpg", data: invoiceTaxiData)
        registerFile(path: "/Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md", name: "implementation_plan.md", data: planData)
        registerFile(path: "/Users/demo/Documents/analytics.ipynb", name: "analytics.ipynb", data: notebookData)

        // MARK: MCP Servers
        mcpServers = [
            McpServerState(
                spec: McpServerSpec(serverName: "github", command: "npx -y @modelcontextprotocol/server-github"),
                status: "MCP_SERVER_STATUS_READY",
                tools: [
                    McpToolDefinition(name: "create_pull_request", description: Self.t("创建或更新 GitHub Pull Request", "建立或更新 GitHub Pull Request", "Create or update a GitHub Pull Request", "GitHub Pull Request を作成または更新", "GitHub Pull Request oluştur veya güncelle"), serverName: "github", jsonSchemaString: "{\"properties\":{\"title\":{\"type\":\"string\"},\"base\":{\"type\":\"string\"}},\"required\":[\"title\"]}"),
                    McpToolDefinition(name: "get_issue", description: Self.t("读取指定 Issue 与评论", "讀取指定 Issue 與留言", "Read GitHub issue details and comments", "指定した Issue の詳細とコメントを取得", "Belirtilen GitHub Issue detaylarını ve yorumlarını oku"), serverName: "github", jsonSchemaString: "{\"properties\":{\"issue_number\":{\"type\":\"integer\"}},\"required\":[\"issue_number\"]}"),
                    McpToolDefinition(name: "list_commits", description: Self.t("列出仓库近期提交记录", "列出儲存庫近期提交紀錄", "List recent commits in a repository", "リポジトリの直近コミット履歴を一覧取得", "Depodaki son commit geçmişini listele"), serverName: "github", jsonSchemaString: "{\"properties\":{\"sha\":{\"type\":\"string\"}}}"),
                    McpToolDefinition(name: "search_code", description: Self.t("跨仓库全文代码检索", "跨儲存庫全文程式碼搜尋", "Full-text code search across repositories", "リポジトリ横断の全文コード検索を実行", "Depolar genelinde tam metin kod araması yap"), serverName: "github", jsonSchemaString: "{\"properties\":{\"q\":{\"type\":\"string\"}},\"required\":[\"q\"]}")
                ],
                serverInfo: McpServerInfoDetail(name: "github-mcp", version: "2.4.0"),
                instructions: Self.t("GitHub 仓库、Issue 与 PR 自动化工具", "GitHub 儲存庫、Issue 與 PR 自動化工具", "GitHub repositories, issues, and PR automation", "GitHub リポジトリ・Issue・PR 自動化ツール", "GitHub depoları, Issue ve PR otomasyon araçları")
            ),
            McpServerState(
                spec: McpServerSpec(serverName: "postgres-prod", command: "uvx mcp-postgres --readonly"),
                status: "MCP_SERVER_STATUS_READY",
                tools: [
                    McpToolDefinition(name: "query", description: Self.t("执行只读 SQL 查询并格式化结果", "執行唯讀 SQL 查詢並格式化結果", "Run a read-only SQL query and format rows", "読み取り専用 SQL クエリを実行して整形表示", "Salt okunur SQL sorgusu çalıştır ve satırları biçimlendir"), serverName: "postgres-prod", jsonSchemaString: "{\"properties\":{\"sql\":{\"type\":\"string\"}},\"required\":[\"sql\"]}"),
                    McpToolDefinition(name: "explain_analyze", description: Self.t("查看 SQL 查询执行计划与索引命中", "檢視 SQL 查詢執行計畫與索引命中", "Inspect query execution plan and index scans", "SQL 実行計画とインデックス利用状況を診断", "SQL sorgu yürütme planını ve indeks kullanımını incele"), serverName: "postgres-prod", jsonSchemaString: "{\"properties\":{\"sql\":{\"type\":\"string\"}},\"required\":[\"sql\"]}"),
                    McpToolDefinition(name: "describe_table", description: Self.t("检查表字段、索引与外键约束", "檢查資料表欄位、索引與外鍵約束", "Inspect table columns, indexes, and foreign keys", "テーブルのカラム・インデックス・外部キーを確認", "Tablo sütunlarını, indeksleri ve yabancı anahtarları incele"), serverName: "postgres-prod", jsonSchemaString: "{\"properties\":{\"table\":{\"type\":\"string\"}},\"required\":[\"table\"]}")
                ],
                serverInfo: McpServerInfoDetail(name: "postgres-readonly", version: "1.3.1"),
                instructions: Self.t("只读数据库诊断与执行计划检查", "唯讀資料庫診斷與執行計畫檢查", "Read-only PostgreSQL schema and query diagnostics", "PostgreSQL 読み取り専用スキーマ＆クエリ診断", "Salt okunur PostgreSQL şema ve sorgu tanılama")
            ),
            McpServerState(
                spec: McpServerSpec(serverName: "xcode-mcp", command: "xcrun mcpbridge"),
                status: "MCP_SERVER_STATUS_READY",
                tools: [
                    McpToolDefinition(name: "build_scheme", description: Self.t("触发 Xcode Scheme 增量构建并返回诊断结果", "觸發 Xcode Scheme 增量建置並回傳診斷結果", "Build an Xcode scheme incrementally and return diagnostics", "Xcode スキームの差分ビルドを実行し診断結果を返す", "Xcode şemasını artımlı derle ve tanılama sonuçlarını döndür"), serverName: "xcode-mcp", jsonSchemaString: "{\"properties\":{\"scheme\":{\"type\":\"string\"}},\"required\":[\"scheme\"]}"),
                    McpToolDefinition(name: "list_destinations", description: Self.t("列出可用 iOS 模拟器与无线调试真机", "列出可用 iOS 模擬器與無線除錯實機", "List available iOS simulators and paired physical devices", "利用可能な iOS シミュレータと実機デバイスを一覧表示", "Kullanılabilir iOS simülatörlerini ve eşleştirilmiş fiziksel cihazları listele"), serverName: "xcode-mcp", jsonSchemaString: "{\"properties\":{\"platform\":{\"type\":\"string\"}}}")
                ],
                serverInfo: McpServerInfoDetail(name: "xcode-mcpbridge", version: "2.2.0"),
                instructions: Self.t("Xcode 工程构建、诊断与测试执行接口", "Xcode 專案建置、診斷與測試執行介面", "Xcode build, diagnostics, and simulator bridge", "Xcode ビルド・静的診断・シミュレータ連携ブリッジ", "Xcode derleme, tanılama ve simülatör köprüsü")
            ),
            McpServerState(
                spec: McpServerSpec(serverName: "slack-bridge", command: "node slack-mcp.js"),
                status: "MCP_SERVER_STATUS_ERROR",
                tools: [],
                serverInfo: McpServerInfoDetail(name: "slack-bridge", version: "0.9.8"),
                instructions: Self.t("Slack 频道通知推送网关（OAuth Token 已过期）", "Slack 頻道通知推播閘道（OAuth Token 已過期）", "Slack channel notification gateway (OAuth token expired)", "Slack チャンネル通知ゲートウェイ（OAuth トークン期限切れ）", "Slack kanal bildirim gateway'i (OAuth token süresi doldu)")
            )
        ]

        // MARK: Skills
        skills = [
            SkillInfo(name: "swiftui-audit", description: Self.t("SwiftUI 列表性能、@Observable 渲染与无障碍审计", "SwiftUI 清單效能、@Observable 渲染與輔助使用稽核", "Audit SwiftUI list diffing, @Observable invalidation, and accessibility", "SwiftUI リスト描画性能・@Observable 監視・アクセシビリティ監査", "SwiftUI liste performansı, @Observable yenileme ve erişilebilirlik denetimi"), path: "/Users/demo/.gemini/config/skills/swiftui-audit/SKILL.md", content: Self.t("# SwiftUI Audit\n检查长列表视图复用、主线程隔离与动态字体适配。", "# SwiftUI Audit\n檢查長清單檢視重複使用、主執行緒隔離與動態字體支援。", "# SwiftUI Audit\nInspect list cell reuse, main-actor isolation, and Dynamic Type support.", "# SwiftUI Audit\n長いリストの再利用・MainActor 分離・Dynamic Type 対応を検査します。", "# SwiftUI Audit\nUzun liste hücre yeniden kullanımı, MainActor izolasyonu ve Dynamic Type desteğini inceler.")),
            SkillInfo(name: "go-test-race", description: Self.t("执行 go test -race 并定位并发竞态与连接泄漏", "執行 go test -race 並定位並行競態與連線外洩", "Run go test -race and diagnose data races or goroutine leaks", "go test -race を実行しデータ競合や goroutine リークを特定", "go test -race çalıştırarak veri yarışlarını ve goroutine sızıntılarını tespit eder"), path: "/Users/demo/.gemini/config/skills/go-test-race/SKILL.md", content: Self.t("# Go Test Race\n自动排查 goroutine 泄漏与并发 map 读写竞态。", "# Go Test Race\n自動追查 goroutine 外洩與並行 map 讀寫競態。", "# Go Test Race\nAutomatically pinpoint goroutine leaks and concurrent map access races.", "# Go Test Race\ngoroutine リークや並行 map アクセスの競合を自動検出します。", "# Go Test Race\nGoroutine sızıntılarını ve eşzamanlı map erişim yarışlarını otomatik tespit eder.")),
            SkillInfo(name: "sql-migration-review", description: Self.t("Zero-downtime PostgreSQL DDL 与回滚脚本审校", "Zero-downtime PostgreSQL DDL 與回滾腳本審查", "Review zero-downtime PostgreSQL DDL migrations and rollback safety", "無停止 PostgreSQL DDL とロールバック安全性のレビュー", "Kesintisiz PostgreSQL DDL geçişlerini ve geri alma güvenliğini inceler"), path: "/Users/demo/.gemini/config/skills/sql-migration-review/SKILL.md", content: Self.t("# SQL Migration Review\n确保所有索引使用 CONCURRENTLY 创建并附带回滚脚本。", "# SQL Migration Review\n確保所有索引使用 CONCURRENTLY 建立並附帶回滾腳本。", "# SQL Migration Review\nEnsure indexes use CONCURRENTLY and include reversible rollback statements.", "# SQL Migration Review\nすべてのインデックスが CONCURRENTLY で作成され、ロールバック手順があるか確認します。", "# SQL Migration Review\nTüm indekslerin CONCURRENTLY ile oluşturulduğunu ve geri alma betiği içerdiğini doğrular.")),
            SkillInfo(name: "invoice-reconcile", description: Self.t("发票 OCR 识别、分类与费用对账汇总", "發票 OCR 辨識、分類與費用對帳彙整", "OCR receipt extraction, categorization, and expense reconciliation", "領収書 OCR 抽出・費目分類・経費精算突合", "OCR fiş çıkarımı, kategorize etme ve masraf mutabakatı"), path: "/Users/demo/.gemini/config/skills/invoice-reconcile/SKILL.md", content: Self.t("# Invoice Reconcile\n识别电子发票商户、单号与价税合计金额。", "# Invoice Reconcile\n辨識電子發票商戶、發票號碼與含稅總計金額。", "# Invoice Reconcile\nExtract merchant names, receipt IDs, and tax-inclusive totals.", "# Invoice Reconcile\n領収書の店舗名・伝票番号・税込合計金額を抽出します。", "# Invoice Reconcile\nE-fiş satıcı adını, fiş numarasını ve KDV dahil toplam tutarı çıkarır.")),
            SkillInfo(name: "release-checklist", description: Self.t("Xcode Archive、签名校验与 TestFlight 灰度检查", "Xcode Archive、簽章驗證與 TestFlight 漸進式發布檢查", "Verify Xcode Archive, signing identity, and TestFlight release notes", "Xcode Archive・署名検証・TestFlight リリース前チェック", "Xcode Archive, imza kimliği ve TestFlight sürüm notlarını doğrular"), path: "/Users/demo/.gemini/config/skills/release-checklist/SKILL.md", content: Self.t("# Release Checklist\n核验 Bundle Version、签名证书指纹与崩溃符号表上传。", "# Release Checklist\n核驗 Bundle Version、簽章憑證指紋與閃退符號表上傳。", "# Release Checklist\nValidate bundle version, signing certificate fingerprint, and dSYM upload.", "# Release Checklist\nバンドル番号・署名証明書フィンガープリント・dSYM アップロードを確認します。", "# Release Checklist\nBundle sürümünü, imza sertifikası parmak izini ve dSYM yüklemesini doğrular."))
        ]

        // MARK: Plugins & Providers (Aligned with CascadePluginItem & PluginAuthProviderItem)
        plugins = [
            [
                "id": "plugin-git-inspector",
                "name": "Git & PR Inspector",
                "description": Self.t("实时读取分支状态、Diff 与 GitHub Pull Request", "即時讀取分支狀態、Diff 與 GitHub Pull Request", "Inspect branch status, diffs, and GitHub Pull Requests in real time", "ブランチ状態・コード差分・GitHub Pull Request をリアルタイム確認", "Branch durumunu, diff'leri ve GitHub Pull Request'leri gerçek zamanlı incele"),
                "version": "1.8.2",
                "enabled": true,
                "installed": true,
                "kind": "plugin",
                "icon": "arrow.triangle.branch",
                "authStatus": "authenticated",
                "accounts": ["alex@github.com"]
            ],
            [
                "id": "plugin-xcode-bridge",
                "name": "Xcode Wireless Bridge",
                "description": Self.t("真机无线调试状态监测与构建日志流推送", "實機無線除錯狀態監測與建置日誌串流推播", "Monitor wireless device pairing state and stream build logs", "ワイヤレスデバッグ接続状態の監視とビルドログのリアルタイム配信", "Kablosuz cihaz eşleştirme durumunu izle ve derleme günlüklerini canlı aktar"),
                "version": "2.1.0",
                "enabled": true,
                "installed": true,
                "kind": "plugin",
                "icon": "hammer",
                "authStatus": "authenticated",
                "accounts": ["Apple Developer Team"]
            ],
            [
                "id": "plugin-notion-sync",
                "name": "Notion Knowledge Sync",
                "description": Self.t("将技术评审与会议纪要一键归档至团队知识库", "將技術評審與會議紀錄一鍵封存至團隊知識庫", "Archive architecture reviews and meeting notes to Notion", "設計レビューや議事録をワンタップでチーム Notion にアーカイブ", "Mimari incelemeleri ve toplantı notlarını tek dokunuşla Notion'a arşivle"),
                "version": "0.9.4",
                "enabled": false,
                "installed": false,
                "kind": "plugin",
                "icon": "doc.text",
                "authStatus": "unauthenticated",
                "accounts": []
            ]
        ]

        pluginProviders = [
            [
                "id": "github",
                "name": "GitHub OAuth",
                "signedIn": true
            ],
            [
                "id": "apple",
                "name": "Apple Developer",
                "signedIn": true
            ],
            [
                "id": "notion",
                "name": "Notion Workspace",
                "signedIn": false
            ]
        ]

        // MARK: Automations (Aligned with AutomationSidecarItem & AutomationEventItem)
        let demoTZ = Self.t("Asia/Shanghai", "Asia/Taipei", "America/Los_Angeles", "Asia/Tokyo", "Europe/Istanbul")
        automations = [
            [
                "id": "auto-nightly-ci",
                "name": Self.t("夜间回归测试巡检", "夜間迴歸測試巡檢", "Nightly Regression Suite", "夜間リグレッション自動巡回", "Gece Regresyon Test Paketi"),
                "description": Self.t("每日凌晨执行 Go 竞态单测与 iOS 无头编译检查，异常时通过 APNs 推送摘要。", "每日凌晨執行 Go 競態單元測試與 iOS 無頭編譯檢查，異常時透過 APNs 推播摘要。", "Run go test -race and headless iOS build checks every night with APNs summaries.", "毎晩 go test -race とヘッドレス iOS ビルド検証を実行し、失敗時に APNs 通知します。", "Her gece go test -race ve başsız iOS derleme kontrollerini çalıştırır, hatalarda APNs özeti gönderir."),
                "status": "RUNNING",
                "cronExpression": "0 2 * * *",
                "timeZone": demoTZ,
                "model": "gemini-4-neon-high",
                "prompt": Self.t("运行 go test -race ./... 与 iOS 编译检查，若有失败则推送错误摘要。", "執行 go test -race ./... 與 iOS 編譯檢查，若有失敗則推播錯誤摘要。", "Run go test -race ./... and iOS build checks; notify on failure.", "go test -race ./... と iOS ビルド検証を実行し、失敗時に要約を通知。", "go test -race ./... ve iOS derleme kontrollerini çalıştır; hata durumunda özeti bildir."),
                "lastRunAt": isoAgo(minutes: 420),
                "nextRunAt": Self.iso(now.addingTimeInterval(6 * 3600)),
                "enabled": true,
                "workspaceUri": "file:///Users/demo/Projects/antigravity-mobile"
            ],
            [
                "id": "auto-quota-alert",
                "name": Self.t("配额水位与重置监测", "額度水位與重置監測", "Quota Headroom Watch", "クォータ残量＆リセット監視", "Kota Doluluk ve Sıfırlama İzleme"),
                "description": Self.t("每小时巡检 5h / Weekly 与 Argon 池余量，低于 20% 时推送切号提醒。", "每小時巡檢 5h / Weekly 與 Argon 池餘量，低於 20% 時推播切換帳號提醒。", "Check 5h, Weekly, and Argon pools hourly and alert below 20%.", "毎時 5h・週間・Argon の各枠残量を監視し、20% 未満でアカウント切替を通知します。", "Saatlik olarak 5 saatlik, haftalık ve Argon havuzlarını kontrol eder; %20 altına inince uyarır."),
                "status": "READY",
                "cronExpression": "0 * * * *",
                "timeZone": demoTZ,
                "model": "gemini-4-hydrogen-high",
                "prompt": Self.t("每小时检查各账号 5h 额度池余量，低于 20% 时提醒切换备用账号。", "每小時檢查各帳號 5h 額度池餘量，低於 20% 時提醒切換備用帳號。", "Check 5h model quota headroom hourly and alert below 20%.", "1時間ごとに各アカウントの 5h 枠残量を監視し、20% 未満で切替を通知。", "Her saat hesapların 5 saatlik model kotasını kontrol et ve %20 altındaysa yedek hesaba geçiş uyarısı gönder."),
                "lastRunAt": isoAgo(minutes: 28),
                "nextRunAt": Self.iso(now.addingTimeInterval(32 * 60)),
                "enabled": true,
                "workspaceUri": ""
            ],
            [
                "id": "auto-friday-digest",
                "name": Self.t("周五版本发布周报", "週五版本發布週報", "Friday Release Digest", "金曜リリース週次ダイジェスト", "Cuma Sürüm Özeti"),
                "description": Self.t("汇总本周合并 PR、线上 P99 延迟与未闭环 Issue 生成发布周报。", "彙整本週合併 PR、線上 P99 延遲與未解決 Issue 生成發布週報。", "Summarize merged PRs, P99 latency, and open issues into a Markdown digest.", "今週の PR・P99 レイテンシ・未解決 Issue を Markdown 週報にまとめます。", "Bu hafta birleştirilen PR'ları, P99 gecikmesini ve açık Issue'ları Markdown özetine dönüştürür."),
                "status": "STOPPED",
                "cronExpression": "0 17 * * 5",
                "timeZone": demoTZ,
                "model": "claude-opus-5-5-high",
                "prompt": Self.t("汇总本周 PR 合并清单、线上崩溃率与未闭环 Issue，生成 Markdown 周报。", "彙整本週 PR 合併清單、線上閃退率與未解決 Issue，生成 Markdown 週報。", "Summarize merged PRs, crash-free rate, and open issues in Markdown.", "今週マージされた PR・クラッシュフリー率・未解決 Issue を Markdown 週報に集計。", "Bu hafta birleştirilen PR'ları, çökmesiz oturum oranını ve açık Issue'ları Markdown olarak özetle."),
                "lastRunAt": isoAgo(minutes: 4320),
                "enabled": false,
                "workspaceUri": "file:///Users/demo/Projects/antigravity-mobile"
            ]
        ]

        automationEvents = [
            ["id": "evt-1", "scheduleId": "auto-nightly-ci", "sidecarId": "auto-nightly-ci", "conversationId": "demo-0001-upload", "status": "SUCCESS", "message": Self.t("41/41 项测试通过 · iOS 编译零警告", "41/41 項測試通過 · iOS 編譯零警告", "41/41 tests passed · iOS build clean", "41/41 テスト通過 · iOS ビルド警告ゼロ", "41/41 test geçti · iOS derlemesi uyarısız"), "timestamp": isoAgo(minutes: 420)],
            ["id": "evt-2", "scheduleId": "auto-quota-alert", "sidecarId": "auto-quota-alert", "conversationId": "demo-0012-swarm", "status": "SUCCESS", "message": Self.t("Ultra 5h 76.4% · Pro Argon 24.6%（已提示）", "Ultra 5h 76.4% · Pro Argon 24.6%（已通知）", "Ultra 5h 76.4% · Pro Argon 24.6% (alert sent)", "Ultra 5h 76.4% · Pro Argon 24.6%（通知済み）", "Ultra 5 sa %76,4 · Pro Argon %24,6 (uyarı gönderildi)"), "timestamp": isoAgo(minutes: 28)],
            ["id": "evt-3", "scheduleId": "auto-nightly-ci", "sidecarId": "auto-nightly-ci", "conversationId": "demo-0014-running", "status": "RUNNING", "message": Self.t("正在执行 iOS xcodebuild 增量校验...", "正在執行 iOS xcodebuild 增量驗證...", "Running incremental iOS xcodebuild check...", "iOS xcodebuild 差分ビルド検証を実行中...", "Artımlı iOS xcodebuild kontrolü çalıştırılıyor..."), "timestamp": isoAgo(minutes: 425)],
            ["id": "evt-4", "scheduleId": "auto-friday-digest", "sidecarId": "auto-friday-digest", "conversationId": "demo-0005-redesign", "status": "SKIPPED", "message": Self.t("定时任务已暂停", "排程任務已暫停", "Automation paused", "定期実行は一時停止中", "Otomasyon duraklatıldı"), "timestamp": isoAgo(minutes: 1440)]
        ]

        // MARK: Workflow Templates
        workflowTemplates = Self.defaultDemoWorkflowTemplates()

        // MARK: Global Daemon & Running Tasks + Logs
        globalDaemonTasks = [
            [
                "taskId": "task-demo-upload-build",
                "conversationId": "demo-0001-upload",
                "conversationTitle": Self.t("附件流式上传与 SHA-256 校验", "附件串流上傳與 SHA-256 驗證", "Streaming attachment upload & SHA-256", "添付ファイルのストリーム送信とSHA-256検証", "Akışlı ek yükleme ve SHA-256 doğrulama"),
                "commandLine": "go test -v ./internal/gateway -run TestAttachmentUpload",
                "toolSummary": Self.t("运行网关附件上传单测", "執行閘道附件上傳單元測試", "Run gateway attachment upload tests", "ゲートウェイ添付アップロード単体テストを実行", "Gateway ek yükleme birim testlerini çalıştır"),
                "startedAt": isoAgo(minutes: 2),
                "isDaemon": false,
                "elapsedSeconds": 24,
                "running": true
            ],
            [
                "taskId": "task-vite-daemon",
                "conversationId": "demo-0014-running",
                "conversationTitle": Self.t("本地 HMR 守护进程与竞态测试", "本機 HMR 常駐程式與競態測試", "Local HMR dev server & race suite", "ローカルHMR常駐サーバーとレース検証", "Yerel HMR geliştirme sunucusu ve yarış testi"),
                "commandLine": "npm run dev -- --host 0.0.0.0 --port 5173",
                "toolSummary": Self.t("Web 控制台热更新守护进程", "Web 控制台熱重載常駐程式", "Web Console HMR Dev Server", "Web コンソール HMR 開発サーバー", "Web Konsol HMR Geliştirme Sunucusu"),
                "startedAt": isoAgo(minutes: 6),
                "isDaemon": true,
                "elapsedSeconds": 360,
                "running": true
            ],
            [
                "taskId": "task-go-race",
                "conversationId": "demo-0014-running",
                "conversationTitle": Self.t("本地 HMR 守护进程与竞态测试", "本機 HMR 常駐程式與競態測試", "Local HMR dev server & race suite", "ローカルHMR常駐サーバーとレース検証", "Yerel HMR geliştirme sunucusu ve yarış testi"),
                "commandLine": "go test -race -count=1 ./internal/cockpit/...",
                "toolSummary": Self.t("执行 Go 并发竞态回归测试", "執行 Go 並行競態迴歸測試", "Run Go race-detector suite", "Go 並行レース検出テストを実行", "Go eşzamanlılık yarış tespit testlerini çalıştır"),
                "startedAt": isoAgo(minutes: 1.5),
                "isDaemon": false,
                "elapsedSeconds": 90,
                "running": true
            ]
        ]

        taskLogs = [
            "task-demo-upload-build": """
            === RUN   TestAttachmentUpload
            === RUN   TestAttachmentUpload/multipart_csv_and_image
            [14:12:01] POST /api/v1/attachments X-File-Name=sales_q3.csv (1842 B) -> 200 OK id=9f2a4c1b
            [14:12:02] POST /api/v1/attachments X-File-Name=screenshot.png (41280 B) -> 200 OK id=3d8e10aa
            [14:12:03] SHA-256 verification passed · inbox file persisted
            --- PASS: TestAttachmentUpload/multipart_csv_and_image (0.14s)
            === RUN   TestAttachmentUpload/oversized_payload_guard
            --- PASS: TestAttachmentUpload/oversized_payload_guard (0.04s)
            PASS
            """,
            "task-vite-daemon": """
            > @multigravity/web-console@1.4.0 dev
            > vite --host 0.0.0.0 --port 5173

              VITE v6.2.1  ready in 312 ms

              ➜  Local:   http://localhost:5173/
              ➜  Network: http://192.168.50.10:5173/
            [hmr] connected 2 clients (desktop-safari, ios-webview)
            [hmr] updated src/components/ArtifactPreview.tsx in 19ms
            """,
            "task-go-race": """
            === RUN   TestCockpitQuotaAggregation
            --- PASS: TestCockpitQuotaAggregation (0.42s)
            === RUN   TestSwarmBoardBroadcastConcurrency
            [trace] 16 goroutines reading/writing SwarmSnapshot simultaneously
            --- PASS: TestSwarmBoardBroadcastConcurrency (1.18s)
            === RUN   TestEnsureAntigravityStateDBs
            ... running sqlite wal verification (12/14 assertions done)
            """
        ]

        // MARK: Subagent Conversations (clickable inside demo-0011-workflow)
        let sub1 = Conversation(
            id: "demo-subagent-audit-1",
            title: Self.t("安全扫描：SQL 注入与越权", "安全掃描：SQL 注入與越權", "Security Scan: SQL Injection & AuthZ", "セキュリティスキャン：SQLi ＆ 認可検証", "Güvenlik Taraması: SQL Injection ve Yetkilendirme", vi: "Quét bảo mật: SQL Injection & AuthZ", ko: "보안 스캔: SQL 인젝션 및 권한 검증", ptBR: "Varredura: SQL Injection e AuthZ", ru: "Проверка: SQL-инъекции и AuthZ", es: "Escaneo: SQL Injection y AuthZ", de: "Sicherheitsscan: SQLi & AuthZ", fr: "Audit sécurité : SQLi & AuthZ", id: "Pindai Keamanan: SQLi & AuthZ", th: "สแกนความปลอดภัย: SQLi และ AuthZ", it: "Scansione sicurezza: SQLi e AuthZ", pl: "Skan bezpieczeństwa: SQLi i AuthZ", ar: "فحص الأمان: SQL Injection وAuthZ", uk: "Сканування безпеки: SQL Injection та AuthZ", he: "סריקת אבטחה: SQL Injection ו-AuthZ", ms: "Imbasan Keselamatan: SQL Injection & AuthZ"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("14秒", "14秒", "14s", "14秒", "14 sn"),
            messages: [
                Self.userMsg(
                    id: "sub1-u0",
                    step: 0,
                    text: Self.t("全面扫描 `handlers/rule_eval.go` 与 `repo/score_store.go` 的参数绑定、租户隔离和 Token 校验逻辑。", "全面掃描 `handlers/rule_eval.go` 與 `repo/score_store.go` 的參數繫結、租戶隔離與 Token 驗證邏輯。", "Scan `handlers/rule_eval.go` and `repo/score_store.go` for parameter binding, tenant isolation, and auth token validation.", "`handlers/rule_eval.go` と `repo/score_store.go` のパラメータバインド・テナント分離・トークン検証を全面スキャンして。", "Parametre bağlama, kiracı izolasyonu ve auth token doğrulaması için `handlers/rule_eval.go` ve `repo/score_store.go` dosyalarını kapsamlı tara."),
                    timestamp: isoAgo(minutes: 25)
                ),
                Self.toolMsg(
                    id: "sub1-t1",
                    step: 1,
                    tools: ["grep_search", "read_file", "run_command"],
                    thinking: Self.t("检查 14 个风控 handler 的 SQL 拼接与租户条件注入点，重点核对 ORDER BY 和动态过滤条件。", "檢查 14 個風控 handler 的 SQL 拼接與租戶條件注入點，重點核對 ORDER BY 與動態篩選條件。", "Auditing SQL string building and tenant isolation across 14 handlers, focusing on dynamic ORDER BY clauses.", "14 個のハンドラで SQL 構築とテナント分離を監査し、動的 ORDER BY 句を中心に検査します。", "Dinamik ORDER BY ifadelerine odaklanarak 14 handler'da SQL birleştirme ve kiracı izolasyonu denetleniyor."),
                    thinkingDuration: "4.6s",
                    toolDetails: [
                        ["name": "grep_search", "summary": "ORDER BY|fmt.Sprintf in internal/repo/", "status": "done", "duration": "0.3s", "stepIndex": 1],
                        ["name": "read_file", "summary": "repo/score_store.go (L60-L125)", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "run_command", "summary": "gosec -quiet ./handlers/... ./repo/...", "status": "done", "duration": "1.9s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "sub1-a2",
                    step: 2,
                    model: "claude-opus-5-5-high",
                    modelName: "Claude Opus 5.5 (High)",
                    text: Self.t(
                        """
                        已完成 **安全扫描**（共检查 14 个 handler，发现 1 处中高危问题）：

                        1. **`repo/score_store.go:88` 动态排序字段未做白名单校验**
                           - 当前直接拼接 `sortBy` 进 `ORDER BY %s`
                           - **修复建议**：映射为允许列字典 `allowedSortCols[sortBy]`。
                        2. **租户隔离检查通过 ✅**
                           - 所有查询均强制注入 `tenant_id = $1`。
                        """,
                        """
                        已完成 **安全掃描**（共檢查 14 個 handler，發現 1 處中高風險問題）：

                        1. **`repo/score_store.go:88` 動態排序欄位未做白名單驗證**
                           - 目前直接拼接 `sortBy` 進 `ORDER BY %s`
                           - **修復建議**：映射為允許欄位字典 `allowedSortCols[sortBy]`。
                        2. **租戶隔離檢查通過 ✅**
                           - 所有查詢均強制注入 `tenant_id = $1`。
                        """,
                        """
                        Completed **Security Scan** (14 handlers inspected, 1 high-severity finding):

                        1. **Unvalidated dynamic sort column in `repo/score_store.go:88`**
                           - Currently interpolates `sortBy` directly into `ORDER BY %s`.
                           - **Recommendation**: Map via `allowedSortCols[sortBy]` allowlist.
                        2. **Tenant isolation checks passed ✅**
                           - All queries enforce `tenant_id = $1`.
                        """,
                        """
                        **セキュリティスキャン**を完了しました（14 ハンドラを検査、重大度高の指摘 1 件）：

                        1. **`repo/score_store.go:88` の動的ソート列にホワイトリスト検証が未実装**
                           - 現在 `sortBy` をそのまま `ORDER BY %s` に結合しています。
                           - **修正案**：許可カラム辞書 `allowedSortCols[sortBy]` 経由でマッピングしてください。
                        2. **テナント分離チェック通過 ✅**
                           - 全クエリで `tenant_id = $1` が強制適用されています。
                        """,
                        """
                        **Güvenlik Taraması** tamamlandı (14 handler incelendi, 1 yüksek öncelikli bulgu):

                        1. **`repo/score_store.go:88` içinde doğrulanmamış dinamik sıralama sütunu**
                           - Şu anda `sortBy` değeri doğrudan `ORDER BY %s` içine ekleniyor.
                           - **Öneri**: İzin listesi haritası `allowedSortCols[sortBy]` üzerinden eşleştirin.
                        2. **Kiracı izolasyonu kontrolleri geçti ✅**
                           - Tüm sorgularda `tenant_id = $1` koşulu zorunlu tutuluyor.
                        """
                    ),
                    timestamp: isoAgo(minutes: 24)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 24),
            unread: false,
            pinned: false,
            modelId: "claude-opus-5-5-high",
            modelName: "Claude Opus 5.5 (High)",
            startedAt: isoAgo(minutes: 25),
            contextMeter: Self.meter(used: 44_200, maxTokens: 200_000, tps: 66.4, ttft: 3.4),
            swarm: nil,
            subagents: [],
            parentConversationId: "demo-0011-workflow",
            subagentRole: Self.t("安全审计专员", "安全稽核專員", "Security Auditor", "セキュリティ監査担当", "Güvenlik Denetçisi"),
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        let sub2 = Conversation(
            id: "demo-subagent-perf-2",
            title: Self.t("压测分析：P99 延迟定位", "壓測分析：P99 延遲定位", "Load Profile: P99 Latency Hotspots", "負荷解析：P99 レイテンシ特定", "Yük Profili: P99 Gecikme Darboğazları", vi: "Đo tải: Điểm nghẽn độ trễ P99", ko: "부하 분석: P99 지연 병목 추적", ptBR: "Perfil de carga: gargalos P99", ru: "Нагрузка: узкие места P99", es: "Carga: cuellos de botella P99", de: "Lastprofil: P99-Latenz-Hotspots", fr: "Charge : pics de latence P99", id: "Profil Beban: Bottleneck Latensi P99", th: "วิเคราะห์โหลด: จุดคอขวด P99", it: "Carico: picchi di latenza P99", pl: "Obciążenie: wąskie gardła P99", ar: "تحليل الحمل: بؤر زمن استجابة P99", uk: "Аналіз навантаження: вузькі місця затримки P99", he: "ניתוח עומסים: צווארי בקבוק בשיהוי P99", ms: "Profil Beban: Titik Panas Kependaman P99"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("11秒", "11秒", "11s", "11秒", "11 sn"),
            messages: [
                Self.userMsg(
                    id: "sub2-u0",
                    step: 0,
                    text: Self.t("分析 `EvaluateRiskBatch` 在 500 QPS 下的 CPU pprof 火焰图，定位 P99 抖动来源。", "分析 `EvaluateRiskBatch` 在 500 QPS 下的 CPU pprof 火焰圖，定位 P99 抖動來源。", "Analyze the CPU pprof flamegraph for `EvaluateRiskBatch` at 500 QPS and locate P99 latency spikes.", "500 QPS 時の `EvaluateRiskBatch` の CPU pprof フレームグラフを解析し、P99 スパイクの原因を特定して。", "500 QPS altında `EvaluateRiskBatch` için CPU pprof flamegraph'ını analiz et ve P99 gecikme sıçramalarının kaynağını bul."),
                    timestamp: isoAgo(minutes: 24)
                ),
                Self.toolMsg(
                    id: "sub2-t1",
                    step: 1,
                    tools: ["run_command", "read_file"],
                    thinking: Self.t("运行压测基准并读取 pprof 热点栈，确认 CPU 与内存分配主要落点。", "執行壓測基準並讀取 pprof 熱點堆疊，確認 CPU 與記憶體配置主要落點。", "Running benchmark profile and inspecting top alloc/CPU frames.", "ベンチマークを実行して pprof のホットスポットとメモリ確保箇所を特定します。", "Benchmark profili çalıştırılıyor ve en yoğun CPU/bellek yığın çerçeveleri inceleniyor."),
                    thinkingDuration: "2.8s",
                    toolDetails: [
                        ["name": "run_command", "summary": "go test -bench=BenchmarkEvaluateRiskBatch -cpuprofile=cpu.out", "status": "done", "duration": "3.4s", "stepIndex": 1],
                        ["name": "read_file", "summary": "engine/evaluator.go (L110-L184)", "status": "done", "duration": "0.2s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "sub2-a2",
                    step: 2,
                    model: "gemini-4-hydrogen-high",
                    modelName: "Gemini 4 Hydrogen (High)",
                    text: Self.t(
                        """
                        压测采样已完成，P99 耗时 **184ms** 主要集中在两处：

                        - `regexp.Compile` 在规则循环内重复编译（占总 CPU 44%），改用启动期预编译后可降至 **< 1%**。
                        - `sync.Pool` 复用临时评分切片可减少 68% GC 停顿。
                        """,
                        """
                        壓測採樣已完成，P99 耗時 **184ms** 主要集中在兩處：

                        - `regexp.Compile` 在規則迴圈內重複編譯（佔總 CPU 44%），改用啟動期預編譯後可降至 **< 1%**。
                        - `sync.Pool` 重複使用暫存評分切片可減少 68% GC 停頓。
                        """,
                        """
                        Profiling complete — **184ms P99** stems from two bottlenecks:

                        - Re-compiling `regexp.Compile` inside the rule loop (44% CPU); pre-compiling at startup drops this to **< 1%**.
                        - Reusing scratch score slices via `sync.Pool` cuts GC pauses by 68%.
                        """,
                        """
                        プロファイリングが完了しました。**P99 184ms** のボトルネックは主に 2 箇所です：

                        - ルール評価ループ内で `regexp.Compile` を毎回再コンパイル（CPU の 44% を消費）。起動時の事前コンパイル化で **1% 未満** に削減できます。
                        - 一時スコアスライスを `sync.Pool` で再利用すると GC 停止時間を 68% 削減可能です。
                        """,
                        """
                        Profilleme tamamlandı — **184ms P99** gecikmesi iki temel darboğazdan kaynaklanıyor:

                        - Kural döngüsü içinde `regexp.Compile` her seferinde yeniden derleniyor (toplam CPU'nun %44'ü); başlangıçta önceden derlemek bunu **%1'in altına** düşürür.
                        - Geçici skor dilimlerini `sync.Pool` ile yeniden kullanmak GC duraklamalarını %68 azaltır.
                        """
                    ),
                    timestamp: isoAgo(minutes: 23)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 23),
            unread: false,
            pinned: false,
            modelId: "gemini-4-hydrogen-high",
            modelName: "Gemini 4 Hydrogen (High)",
            startedAt: isoAgo(minutes: 24),
            contextMeter: Self.meter(used: 68_400, maxTokens: 512_000, tps: 162.5, ttft: 2.1),
            swarm: nil,
            subagents: [],
            parentConversationId: "demo-0011-workflow",
            subagentRole: Self.t("性能压测专家", "效能壓測專家", "Perf Profiler", "性能プロファイラ", "Performans Profilleyicisi"),
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        let sub3 = Conversation(
            id: "demo-subagent-live-3",
            title: Self.t("边界单测自动补全", "邊界單元測試自動補齊", "Edge-Case Unit Test Authoring", "境界値ユニットテスト自動補完", "Uç Durum Birim Testi Yazımı", vi: "Tự động viết unit test biên", ko: "경계값 단위 테스트 자동 작성", ptBR: "Testes unitários de casos de borda", ru: "Юнит-тесты для крайних случаев", es: "Pruebas unitarias de casos límite", de: "Unit-Tests für Grenzfälle", fr: "Tests unitaires des cas limites", id: "Penulisan Unit Test Kasus Tepi", th: "เขียน Unit Test กรณีขอบเขตอัตโนมัติ", it: "Test unitari per casi limite", pl: "Testy jednostkowe przypadków brzegowych", ar: "كتابة اختبارات الوحدة للحالات الحدية", uk: "Юніт-тести для граничних випадків", he: "כתיבת בדיקות יחידה למקרי קצה", ms: "Penulisan Ujian Unit Kes Sempadan"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("运行中", "執行中", "Running", "実行中", "Çalışıyor"),
            messages: [
                Self.userMsg(
                    id: "sub3-u0",
                    step: 0,
                    text: Self.t("根据审计和性能结论，为 `handlers/rule_eval_test.go` 补充白名单校验与批量超时单测。", "根據稽核與效能結論，為 `handlers/rule_eval_test.go` 補充白名單驗證與批次逾時單元測試。", "Add allowlist validation and batch timeout unit tests to `handlers/rule_eval_test.go` based on audit & perf findings.", "監査と性能解析の結果をもとに、`handlers/rule_eval_test.go` にホワイトリスト検証とバッチタイムアウトの単体テストを追加して。", "Denetim ve performans bulgularına göre `handlers/rule_eval_test.go` dosyasına izin listesi doğrulama ve toplu zaman aşımı birim testleri ekle."),
                    timestamp: isoAgo(minutes: 22)
                ),
                Self.toolMsg(
                    id: "sub3-t1",
                    step: 1,
                    tools: ["edit_file", "run_command"],
                    thinking: Self.t("补充 6 组表驱动用例覆盖非法 sortBy 注入和 50ms 上下文取消边界，然后执行 go test -race 验证。", "補充 6 組表格驅動案例涵蓋非法 sortBy 注入與 50ms 上下文取消邊界，再執行 go test -race 驗證。", "Adding 6 table-driven cases for invalid sortBy injection and 50ms context deadline, then running go test -race.", "不正な sortBy 入力と 50ms コンテキストキャンセルを網羅する 6 件のテーブル駆動テストを追加し、go test -race を回します。", "Geçersiz sortBy enjeksiyonu ve 50ms bağlam zaman aşımı için 6 tablo tabanlı test senaryosu ekleniyor, ardından go test -race çalıştırılıyor."),
                    thinkingDuration: "3.9s",
                    toolDetails: [
                        ["name": "edit_file", "summary": "handlers/rule_eval_test.go (+84/-6)", "status": "done", "duration": "0.5s", "stepIndex": 1],
                        ["name": "run_command", "summary": "go test -race -v ./handlers -run TestRuleEval", "status": "running", "duration": "4.2s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "sub3-a2",
                    step: 2,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t("正在写入 6 组表驱动测试用例并执行并发竞态检验，完成后会自动向主流程汇报。", "正在寫入 6 組表格驅動測試案例並執行並行競態檢驗，完成後會自動向主流程回報。", "Writing 6 table-driven test cases and running race checks; will report back to the parent workflow once complete.", "6 パターンのテーブル駆動テストを作成し、`-race` 並行検証を実行中です。完了次第メインフローへ報告します。", "6 tablo tabanlı test senaryosu yazılıyor ve yarış kontrolleri çalıştırılıyor; tamamlandığında ana iş akışına otomatik raporlanacak."),
                    timestamp: isoAgo(minutes: 21.5)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 21.5),
            unread: false,
            pinned: false,
            modelId: "gemini-4-neon-high",
            modelName: "Gemini 4 Neon (High)",
            startedAt: isoAgo(minutes: 22),
            contextMeter: Self.meter(used: 92_600, maxTokens: 512_000, tps: 138.2, ttft: 4.5),
            swarm: nil,
            subagents: [],
            parentConversationId: "demo-0011-workflow",
            subagentRole: Self.t("自动化测试工程师", "自動化測試工程師", "Test Engineer", "テスト自動化エンジニア", "Test Otomasyon Mühendisi"),
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // MARK: - 17 Authentic Antigravity Conversations

        // 1. Pinned Command Approval (triggers Lock Screen Live Activity & Dynamic Island Allow/Deny buttons!)
        let c17CmdApproval = Conversation(
            id: "demo-0017-cmd-approval",
            title: Self.t("生产集群灰度发布与缓存清理", "正式叢集金絲雀發布與快取清理", "Canary rollout & Redis TTL cleanup", "本番カナリア配信とRedisキャッシュ掃除", "Canary dağıtım ve Redis TTL temizliği", vi: "Triển khai canary & dọn dẹp Redis TTL", ko: "카나리 배포 및 Redis TTL 정리", ptBR: "Rollout canário e limpeza de TTL do Redis", ru: "Канареечный релиз и очистка Redis TTL", es: "Despliegue canario y limpieza Redis TTL", de: "Canary-Rollout & Redis-TTL-Bereinigung", fr: "Déploiement canari et nettoyage Redis TTL", id: "Rollout canary & pembersihan Redis TTL", th: "ปล่อยเวอร์ชัน Canary และล้างแคช Redis TTL", it: "Rollout canary e pulizia TTL Redis", pl: "Wdrożenie canary i czyszczenie Redis TTL", ar: "إطلاق تدريجي وتنظيف ذاكرة Redis TTL", uk: "Канарковий реліз та очищення Redis TTL", he: "פריסת Canary וניקוי Redis TTL", ms: "Pelancaran Canary & Pembersihan Redis TTL"),
            workspaceName: Self.t("部署脚本", "部署腳本", "Deploy Scripts", "デプロイ管理", "Dağıtım Betikleri", vi: "Kịch bản Triển khai", ko: "배포 스크립트", ptBR: "Scripts de Deploy", ru: "Скрипты деплоя", es: "Scripts de despliegue", de: "Deploy-Skripte", fr: "Scripts de déploiement", id: "Skrip Deploy", th: "สคริปต์ดีพลอย", it: "Script di deploy", pl: "Skrypty wdrożenia", ar: "سكربتات النشر", uk: "Скрипти розгортання", he: "סקריפטי פריסה", ms: "Skrip Kerahan"),
            workspaceUri: "file:///Users/demo/Projects/deploy-scripts",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("等待审批", "等待審批", "Needs Approval", "承認待ち", "Onay Bekliyor"),
            messages: [
                Self.userMsg(
                    id: "c17-u0",
                    step: 0,
                    text: Self.t("先帮我检查生产 Redis `v1:session:tmp:*` 过期键数量，确认无活跃会话误伤后，再执行灰度清理与网关热重载。", "先幫我檢查正式環境 Redis `v1:session:tmp:*` 過期鍵數量，確認未誤傷活躍工作階段後，再執行金絲雀清理與閘道熱重載。", "Dry-run expired `v1:session:tmp:*` keys in production Redis first; once verified safe, run the cleanup and zero-downtime gateway reload.", "本番 Redis の `v1:session:tmp:*` 期限切れキー件数を先にドライラン確認して。稼働中セッションに影響がないと確認できたら掃除と無停止リロードを実行して。", "Önce üretim Redis'te süresi dolmuş `v1:session:tmp:*` anahtarlarını salt okunur kontrol et; aktif oturumların etkilenmediğini doğrulayınca temizliği ve kesintisiz gateway yeniden yüklemesini çalıştır."),
                    timestamp: isoAgo(minutes: 6)
                ),
                Self.toolMsg(
                    id: "c17-t1",
                    step: 1,
                    tools: ["read_file", "run_command"],
                    thinking: Self.t("先读取 scripts/prod_cleanup.sh 确认只匹配 TTL 已过期前缀，再跑只读 --dry-run 核验命中键数与预计释放内存。", "先讀取 scripts/prod_cleanup.sh 確認僅匹配 TTL 已過期前綴，再執行唯讀 --dry-run 核驗命中鍵數與預計釋放記憶體。", "Inspecting scripts/prod_cleanup.sh to verify strict TTL prefix filtering before running a read-only --dry-run scan.", "`scripts/prod_cleanup.sh` のフィルタ条件を確認した上で、読み取り専用の `--dry-run` スキャンを実行します。", "Salt okunur --dry-run taramasından önce yalnızca süresi dolmuş TTL öneklerinin eşleştiğini doğrulamak için scripts/prod_cleanup.sh inceleniyor."),
                    thinkingDuration: "5.2s",
                    toolDetails: [
                        ["name": "read_file", "summary": "scripts/prod_cleanup.sh (L1-L78)", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "run_command", "summary": "bash scripts/prod_cleanup.sh --dry-run --prefix 'v1:session:tmp:*'", "status": "done", "duration": "1.6s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c17-a2",
                    step: 2,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t(
                        """
                        只读预检已完成，确认零活跃会话受影响：

                        | 检查项 | 预检结果 | 影响 |
                        | --- | ---: | :---: |
                        | 过期键 | **14,218** | 🟢 零活跃 |
                        | 释放内存 | **412 MB** | 🟢 -18.4% |
                        | 网关重载 | `SIGHUP` | 🟢 零断连 |

                        接下来需要执行带写入与重载权限的生产脚本，请确认是否放行。
                        """,
                        """
                        唯讀預先檢查已完成，確認零活躍工作階段受影響：

                        | 檢查項目 | 預檢結果 | 影響 |
                        | --- | ---: | :---: |
                        | 過期鍵 | **14,218** | 🟢 零活躍 |
                        | 釋放記憶體 | **412 MB** | 🟢 -18.4% |
                        | 閘道重載 | `SIGHUP` | 🟢 零中斷 |

                        接下來需要執行具寫入與重載權限的正式腳本，請確認是否核准。
                        """,
                        """
                        Read-only preflight passed with zero active sessions affected:

                        | Check | Result | Impact |
                        | --- | ---: | :---: |
                        | Expired keys | **14,218** | 🟢 Safe |
                        | Freeable RAM | **412 MB** | 🟢 -18.4% |
                        | Reload | `SIGHUP` | 🟢 0 drops |

                        Ready to run the production cleanup & reload command — approve below or directly from your Lock Screen / Dynamic Island.
                        """,
                        """
                        読み取り専用の事前チェックが完了しました。稼働中セッションへの影響はありません：

                        | 項目 | 確認結果 | 影響 |
                        | --- | ---: | :---: |
                        | 期限切れキー | **14,218件** | 🟢 安全 |
                        | 解放メモリ | **412 MB** | 🟢 -18.4% |
                        | 再読込 | `SIGHUP` | 🟢 無停止 |

                        本番クリーンアップとリロードの実行許可をお願いします（ロック画面・Dynamic Island からもワンタップ承認可能です）。
                        """,
                        """
                        Salt okunur ön kontrol başarıyla geçti; aktif oturumlar etkilenmiyor:

                        | Kontrol | Sonuç | Etki |
                        | --- | ---: | :---: |
                        | Süresi dolan | **14.218** | 🟢 Güvenli |
                        | Açılacak RAM | **412 MB** | 🟢 -%18,4 |
                        | Yeniden yükle | `SIGHUP` | 🟢 0 kopma |

                        Üretim temizlik ve yeniden yükleme komutunu çalıştırmaya hazır — aşağıdan ya da doğrudan Kilit Ekranı / Dynamic Island'dan onaylayabilirsiniz.
                        """
                    ),
                    timestamp: isoAgo(minutes: 1)
                )
            ],
            pendingInteraction: [
                "type": "run_command",
                "trajectoryId": "demo-0017-cmd-approval",
                "stepIndex": 2,
                "title": Self.t("请求执行生产终端命令", "請求執行正式環境終端機指令", "Run Production Command", "本番ターミナルコマンドの実行承認", "Üretim Terminal Komutunu Çalıştır"),
                "target": "bash scripts/prod_cleanup.sh --prefix 'v1:session:tmp:*' --reload-gateway",
                "action": "run_command",
                "description": Self.t("将清理 14,218 个已过期 Redis 键并发送 SIGHUP 平滑重载网关配置。", "將清理 14,218 個已過期 Redis 鍵並傳送 SIGHUP 平滑重載閘道設定。", "Deletes 14,218 expired Redis keys and sends SIGHUP for zero-downtime gateway reload.", "期限切れ Redis キー 14,218 件を削除し、SIGHUP で無停止リロードを実行します。", "Süresi dolmuş 14.218 Redis anahtarını siler ve kesintisiz gateway yeniden yüklemesi için SIGHUP gönderir."),
                "options": [
                    ["id": "1", "text": Self.t("允许本次执行", "允許本次執行", "Allow Once", "今回のみ許可", "Bir Kez İzin Ver")],
                    ["id": "2", "text": Self.t("本会话始终允许", "本對話一律允許", "Always Allow in Session", "この会話で常に許可", "Bu Oturumda Her Zaman İzin Ver")],
                    ["id": "5", "text": Self.t("拒绝执行", "拒絕執行", "Deny", "実行を拒否", "Reddet"), "isDeny": true]
                ]
            ],
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 1),
            unread: false,
            pinned: true,
            modelId: "gemini-4-neon-high",
            modelName: "Gemini 4 Neon (High)",
            startedAt: isoAgo(minutes: 6),
            contextMeter: Self.meter(used: 118_400, maxTokens: 512_000, tps: 136.8, ttft: 5.1),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 2. Pinned Streaming Attachment Upload + Running Task + Queued Message (Multigravity)
        let c01Upload = Conversation(
            id: "demo-0001-upload",
            title: Self.t("附件流式上传与 SHA-256 校验", "附件串流上傳與 SHA-256 驗證", "Streaming attachment upload & SHA-256", "添付ファイルのストリーム送信とSHA-256検証", "Akışlı ek yükleme ve SHA-256 doğrulama", vi: "Tải lên tệp đính kèm dạng luồng & kiểm tra SHA-256", ko: "첨부 파일 스트리밍 업로드 및 SHA-256 검증", ptBR: "Envio de anexo em streaming e SHA-256", ru: "Потоковая загрузка файлов и SHA-256", es: "Carga de adjuntos en streaming y SHA-256", de: "Streaming-Anhang-Upload & SHA-256", fr: "Envoi en streaming des pièces jointes et SHA-256", id: "Unggah lampiran streaming & verifikasi SHA-256", th: "อัปโหลดไฟล์แนบแบบสตรีมและตรวจ SHA-256", it: "Upload allegati in streaming e SHA-256", pl: "Strumieniowe wysyłanie załączników i SHA-256", ar: "رفع المرفقات المتدفق والتحقق بـ SHA-256", uk: "Потокове завантаження вкладень і SHA-256", he: "העלאת קבצים מצורפים בהזרמה ואימות SHA-256", ms: "Muat Naik Lampiran Strim & SHA-256"),
            workspaceName: "Multigravity",
            workspaceUri: "file:///Users/demo/Projects/antigravity-mobile",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("运行中", "執行中", "Running", "実行中", "Çalışıyor"),
            messages: [
                Self.userMsg(
                    id: "c01-u0",
                    step: 0,
                    text: Self.t("帮我把移动端大文件附件上传接到本地网关 `Inbox`，落盘按 SHA-256 短 ID 去重，顺手把网关单测也跑一下。", "幫我把行動端大型附件上傳接到本機閘道 `Inbox`，寫入磁碟時按 SHA-256 短 ID 去重，順便把閘道單元測試也跑一下。", "Wire mobile attachment uploads into the local gateway `Inbox` with SHA-256 short-ID deduplication, and run the gateway upload test suite.", "モバイル側の添付ファイル送信をローカルゲートウェイの `Inbox` につないで、SHA-256 短縮 ID で重複排除しつつゲートウェイの単体テストも回して。", "Mobil ek yüklemelerini SHA-256 kısa kimlik tekilleştirmesiyle yerel gateway `Inbox` klasörüne bağla ve gateway yükleme test paketini çalıştır."),
                    timestamp: isoAgo(minutes: 9)
                ),
                Self.stepPlanMsg(
                    id: "c01-sp0",
                    step: 1,
                    items: [
                        ["key": "s1", "title": Self.t("检查网关与 iOS 附件上传协议", "檢查閘道與 iOS 附件上傳協定", "Inspect gateway & iOS upload handlers", "ゲートウェイと iOS 添付処理を調査", "Gateway ve iOS yükleme işleyicilerini incele"), "status": "done"],
                        ["key": "s2", "title": Self.t("接入 io.TeeReader 流式 SHA-256 去重", "接入 io.TeeReader 串流 SHA-256 去重", "Wire streaming io.TeeReader SHA-256 dedup", "ストリーム SHA-256 重複排除を実装", "Akışlı io.TeeReader SHA-256 tekilleştirmesini bağla"), "status": "done"],
                        ["key": "s3", "title": Self.t("适配 iOS 并发直传与引用路径注入", "支援 iOS 並行直傳與引用路徑注入", "Adapt iOS concurrent upload & link injection", "iOS 並列送信と参照リンク挿入に対応", "iOS eşzamanlı yükleme ve yol bağlantısı eklemeyi uyarla"), "status": "done"],
                        ["key": "s4", "title": Self.t("运行网关附件上传单元测试", "執行閘道附件上傳單元測試", "Run gateway attachment upload unit tests", "添付アップロード単体テストを実行", "Gateway ek yükleme birim testlerini çalıştır"), "status": "done"]
                    ]
                ),
                Self.toolMsg(
                    id: "c01-t1",
                    step: 1,
                    tools: ["read_file", "edit_file", "run_command"],
                    thinking: Self.t("读取 internal/gateway/attachments.go 和 iOS APIClient+Attachments.swift，改用流式 io.TeeReader 计算 SHA-256 避免大 PDF 占内存。", "讀取 internal/gateway/attachments.go 與 iOS APIClient+Attachments.swift，改用串流 io.TeeReader 計算 SHA-256 避免大 PDF 佔用記憶體。", "Reading gateway & iOS attachment handlers; switching to streaming io.TeeReader SHA-256 hashing so >50MB PDFs never spike RAM.", "ゲートウェイと iOS の添付処理を確認し、大容量 PDF でもメモリを圧迫しないストリーム SHA-256 計算に変更します。", "Gateway ve iOS ek işleyicileri okunuyor; >50MB PDF'lerin RAM sıçraması yapmaması için akışlı io.TeeReader SHA-256 özetlemeye geçiliyor."),
                    thinkingDuration: "6.4s",
                    toolDetails: [
                        ["name": "read_file", "summary": "internal/gateway/attachments.go (L1-L140)", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "edit_file", "summary": "internal/gateway/attachments.go (+46/-8)", "status": "done", "duration": "0.6s", "stepIndex": 1],
                        ["name": "edit_file", "summary": "ios/Multigravity/Services/APIClient+Attachments.swift (+19/-5)", "status": "done", "duration": "0.4s", "stepIndex": 1],
                        ["name": "run_command", "summary": "go test -v ./internal/gateway -run TestAttachmentUpload", "status": "running", "duration": "24s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c01-a2",
                    step: 2,
                    model: "gemini-4-neon-xhigh",
                    modelName: "Gemini 4 Neon (XHigh)",
                    text: Self.t(
                        """
                        已完成前后两端流式附件上传与 SHA-256 去重：

                        1. **网关接收端点 (`POST /api/v1/attachments`)**：通过 `io.TeeReader` 边落盘边计算 8 位 SHA-256 短 ID，写入 `Inbox/2026-11/`，突破云端 20MB 限制。
                        2. **iOS 并发上传与路径注入**：支持相册、PDF、本地文件直传，自动写入引用行：
                           ```markdown
                           - [sales_q3.csv](/Users/demo/Multigravity/Inbox/2026-11/9f2a4c1b-sales_q3.csv) (1.8 KB)
                           ```
                        3. **后台测试运行中**：正在执行 `go test -v ./internal/gateway -run TestAttachmentUpload`，可点顶部任务条查看实时日志。
                        """,
                        """
                        已完成前後兩端串流附件上傳與 SHA-256 去重：

                        1. **閘道接收端點 (`POST /api/v1/attachments`)**：透過 `io.TeeReader` 邊寫入磁碟邊計算 8 碼 SHA-256 短 ID，儲存至 `Inbox/2026-11/`，突破雲端 20MB 限制。
                        2. **iOS 並行上傳與路徑注入**：支援相簿、PDF、本機檔案直傳，自動寫入引用連結：
                           ```markdown
                           - [sales_q3.csv](/Users/demo/Multigravity/Inbox/2026-11/9f2a4c1b-sales_q3.csv) (1.8 KB)
                           ```
                        3. **背景測試執行中**：正在執行 `go test -v ./internal/gateway -run TestAttachmentUpload`，可點按頂部任務條檢視即時日誌。
                        """,
                        """
                        Implemented end-to-end streaming uploads with SHA-256 deduplication:

                        1. **Gateway Endpoint (`POST /api/v1/attachments`)**: Streams via `io.TeeReader` to compute an 8-char SHA-256 ID while writing to `Inbox/2026-11/`, bypassing cloud 20MB caps.
                        2. **iOS Composer Integration**: Uploads Photos, PDFs, and Files directly over local LAN/Tailscale and injects clean local path links:
                           ```markdown
                           - [sales_q3.csv](/Users/demo/Multigravity/Inbox/2026-11/9f2a4c1b-sales_q3.csv) (1.8 KB)
                           ```
                        3. **Tests Running**: `go test -v ./internal/gateway -run TestAttachmentUpload` is active — tap the live task bar above to tail stdout.
                        """,
                        """
                        フロント・バックエンド双方のストリーム添付アップロードと SHA-256 重複排除を実装しました：

                        1. **ゲートウェイ API（`POST /api/v1/attachments`）**：`io.TeeReader` で書き込みと同時に 8 桁 SHA-256 短縮 ID を計算し `Inbox/2026-11/` へ保存（クラウド 20MB 制限なし）。
                        2. **iOS 直結アップロード**：写真・大容量 PDF・ファイルをローカル直結で送信し、参照パスを自動挿入：
                           ```markdown
                           - [sales_q3.csv](/Users/demo/Multigravity/Inbox/2026-11/9f2a4c1b-sales_q3.csv) (1.8 KB)
                           ```
                        3. **単体テスト実行中**：現在 `go test -v ./internal/gateway -run TestAttachmentUpload` が稼働中です。上部タスクバーからライブログを確認できます。
                        """,
                        """
                        SHA-256 tekilleştirmeli uçtan uca akışlı ek yükleme tamamlandı:

                        1. **Gateway Uç Noktası (`POST /api/v1/attachments`)**: `io.TeeReader` üzerinden akışla diske yazarken 8 karakterli SHA-256 kimliği hesaplayıp `Inbox/2026-11/` altına kaydeder; bulut 20MB sınırını aşar.
                        2. **iOS Doğrudan Yükleme**: Fotoğraflar, PDF'ler ve dosyalar yerel LAN/Tailscale üzerinden doğrudan yüklenir ve temiz yerel yol bağlantıları otomatik eklenir:
                           ```markdown
                           - [sales_q3.csv](/Users/demo/Multigravity/Inbox/2026-11/9f2a4c1b-sales_q3.csv) (1.8 KB)
                           ```
                        3. **Testler Çalışıyor**: `go test -v ./internal/gateway -run TestAttachmentUpload` aktif — canlı çıktıyı izlemek için yukarıdaki görev çubuğuna dokunun.
                        """
                    ),
                    timestamp: isoAgo(minutes: 2)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [
                [
                    "id": "task-demo-upload-build",
                    "stepIndex": 1,
                    "commandLine": "go test -v ./internal/gateway -run TestAttachmentUpload",
                    "toolName": "run_command",
                    "toolSummary": Self.t("运行网关附件上传单测", "執行閘道附件上傳單元測試", "Run gateway attachment upload tests", "ゲートウェイ添付アップロード単体テストを実行", "Gateway ek yükleme birim testlerini çalıştır"),
                    "toolAction": "running",
                    "startedAt": isoAgo(minutes: 2),
                    "isDaemon": false
                ]
            ],
            queuedMessages: [
                [
                    "id": "queue-demo-1",
                    "text": Self.t("测试通过后，再帮我把超过 100MB 时的分块提示和 HTTP 413 响应体补齐。", "測試通過後，再幫我把超過 100MB 時的分塊提示與 HTTP 413 回應內容補齊。", "Once tests pass, also add chunked upload hints and HTTP 413 payload details for >100MB files.", "テスト通過後、100MB 超え時のチャンク案内と HTTP 413 レスポンス仕様も追記して。", "Testler geçtikten sonra 100MB üzeri dosyalar için parçalı yükleme ipuçlarını ve HTTP 413 yanıt gövdesini de ekle."),
                    "createdAt": isoAgo(minutes: 1)
                ]
            ],
            lastModified: ago(minutes: 2),
            unread: false,
            pinned: true,
            modelId: "gemini-4-neon-xhigh",
            modelName: "Gemini 4 Neon (XHigh)",
            startedAt: isoAgo(minutes: 9),
            contextMeter: Self.meter(used: 186_400, maxTokens: 512_000, tps: 132.9, ttft: 7.4),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: Self.demoGitState(
                branch: "feat/attachment-inbox",
                ahead: 2,
                modifiedCount: 2,
                prTitle: "feat(attachments): streaming SHA-256 inbox uploads without 20MB cap",
                prNumber: 421,
                prState: "OPEN"
            ),
            changes: [
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/internal/gateway/attachments.go",
                    fileName: "internal/gateway/attachments.go",
                    actionType: "MODIFY",
                    additions: 46,
                    deletions: 8,
                    diffLines: [
                        ("UNCHANGED", "func handleUploadAttachment(w http.ResponseWriter, r *http.Request) {"),
                        ("DELETE", "    name := r.URL.Query().Get(\"name\")"),
                        ("INSERT", "    name := firstNonEmpty(r.Header.Get(\"X-File-Name\"), r.URL.Query().Get(\"name\"))"),
                        ("INSERT", "    id := shortSHA256Stream(r.Body, tmpFile)[:8]"),
                        ("INSERT", "    dest := filepath.Join(inboxDir, fmt.Sprintf(\"%s-%s\", id, sanitizeName(name)))"),
                        ("UNCHANGED", "    writeJSON(w, http.StatusOK, result)")
                    ]
                ),
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/ios/Multigravity/Services/APIClient+Attachments.swift",
                    fileName: "ios/Multigravity/Services/APIClient+Attachments.swift",
                    actionType: "MODIFY",
                    additions: 19,
                    deletions: 5,
                    diffLines: [
                        ("UNCHANGED", "req.setValue(encodedName, forHTTPHeaderField: \"X-File-Name\")"),
                        ("INSERT", "req.setValue(AttachmentRules.mimeType(for: url), forHTTPHeaderField: \"Content-Type\")"),
                        ("INSERT", "return try JSONDecoder().decode(UploadedAttachment.self, from: data)")
                    ]
                )
            ],
            chapters: [
                ["startStepIndex": 0, "endStepIndexExclusive": 2, "title": Self.t("附件流式落盘与去重设计", "附件串流寫入與去重設計", "Streaming Inbox & SHA-256 Design", "ストリーム保存とSHA-256重複排除", "Akışlı Inbox ve SHA-256 Tasarımı"), "generatedAt": isoAgo(minutes: 5)],
                ["startStepIndex": 2, "endStepIndexExclusive": 3, "title": Self.t("网关与 iOS 端实现及单测", "閘道與 iOS 端實作及單元測試", "Gateway + iOS Impl & Tests", "ゲートウェイ・iOS実装とテスト", "Gateway + iOS Uygulama ve Testler"), "generatedAt": isoAgo(minutes: 2)]
            ]
        )

        // 3. Multi-turn Refactor + Chapters TOC + TurnOutline + Changes + PR #412
        let c10Turns = Conversation(
            id: "demo-0010-turns",
            title: Self.t("移动端网络重试与断线重连优化", "行動端網路重試與斷線重連優化", "Mobile retry backoff & SSE reconnect", "モバイル通信リトライとSSE即時再接続", "Mobil yeniden deneme ve SSE yeniden bağlanma", vi: "Thử lại mạng di động & kết nối lại SSE", ko: "모바일 재시도 백오프 및 SSE 재연결", ptBR: "Backoff móvel e reconexão SSE", ru: "Повторы сети и переподключение SSE", es: "Reintentos móviles y reconexión SSE", de: "Mobiles Retry-Backoff & SSE-Reconnect", fr: "Reconnexion SSE et backoff mobile", id: "Retry backoff seluler & sambung ulang SSE", th: "ปรับปรุง retry เครือข่ายและต่อ SSE อัตโนมัติ", it: "Retry backoff mobile e riconnessione SSE", pl: "Mobilny retry backoff i ponowne połączenie SSE", ar: "تحسين إعادة المحاولة وإعادة اتصال SSE", uk: "Мобільний backoff повторів і перепідключення SSE", he: "אופטימיזציית ניסיונות חוזרים וחיבור מחדש ב-SSE", ms: "Undur Cuba Semula Mudah Alih & Sambung Semula SSE"),
            workspaceName: "Multigravity",
            workspaceUri: "file:///Users/demo/Projects/antigravity-mobile",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("24秒", "24秒", "24s", "24秒", "24 sn"),
            messages: [
                Self.userMsg(id: "c10-u0", step: 0, text: Self.t("帮我排查一下 `APIClient` 弱网和切 Wi-Fi/5G 时的重试与重连逻辑，看看有哪些隐患。", "幫我檢查一下 `APIClient` 在弱網與切換 Wi-Fi/5G 時的重試與重連邏輯，看看有哪些隱患。", "Audit `APIClient` retry and Wi-Fi/5G handoff reconnect behavior for reliability gaps.", "弱回線や Wi-Fi / 5G 切替時の `APIClient` リトライ・再接続処理に問題がないか調査して。", "Zayıf ağ ve Wi-Fi/5G geçişlerinde `APIClient` yeniden deneme ve yeniden bağlanma davranışındaki güvenilirlik açıklarını incele."), timestamp: isoAgo(minutes: 45)),
                Self.toolMsg(
                    id: "c10-t1",
                    step: 1,
                    tools: ["grep_search", "read_file"],
                    thinking: Self.t("检索所有重试循环和 WebSocket/SSE 重连退避计时器，确认是否存在非幂等 POST 重放。", "搜尋所有重試迴圈與 WebSocket/SSE 重連退避計時器，確認是否存在非冪等 POST 重送。", "Searching retry loops and stream reconnect timers to check for non-idempotent POST replays.", "リトライ処理とストリーム再接続タイマーを検索し、非冪等な POST の再送有無を確認します。", "Eşgüçlü olmayan POST tekrar gönderimleri olup olmadığını kontrol etmek için yeniden deneme döngüleri ve akış zamanlayıcıları taranıyor."),
                    thinkingDuration: "4.1s",
                    toolDetails: [
                        ["name": "grep_search", "summary": "retry|reconnect in ios/Multigravity/Services/", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "read_file", "summary": "Services/StreamWatcher.swift (L1-L160)", "status": "done", "duration": "0.2s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c10-a2",
                    step: 2,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t(
                        """
                        排查 `Services/APIClient*.swift` 后定位到 3 个核心问题：

                        1. **401 / 502 重试未区分幂等方法**，超时后的 `POST` 发送请求会被重复提交。
                        2. **SSE 断线重连写死 3 秒延迟**，地铁切 5G 或回局域网恢复体感偏慢。
                        3. **大附件预览未复用内存缓存**，每次退出重进都会重新拉流。
                        """,
                        """
                        檢視 `Services/APIClient*.swift` 後定位到 3 個核心問題：

                        1. **401 / 502 重試未區分冪等方法**，逾時後的 `POST` 傳送請求會被重複提交。
                        2. **SSE 斷線重連寫死 3 秒延遲**，搭捷運切換 5G 或回到區域網路時恢復體感偏慢。
                        3. **大附件預覽未重複使用記憶體快取**，每次關閉重開都會重新拉取串流。
                        """,
                        """
                        Found 3 reliability gaps across `Services/APIClient*.swift`:

                        1. **Non-idempotent retries on 401/502**: timed-out `POST` mutations were retried automatically.
                        2. **Fixed 3s SSE reconnect timer**: sluggish recovery when handing off between Wi-Fi and 5G.
                        3. **Uncached attachment previews**: large artifacts re-downloaded on every sheet reopen.
                        """,
                        """
                        `Services/APIClient*.swift` を調査し、3 つの信頼性課題を特定しました：

                        1. **401 / 502 リトライで冪等性を未判定**：タイムアウトした `POST` 更新系も自動再送されてしまいます。
                        2. **SSE 再接続が 3 秒固定**：Wi-Fi ⇔ 5G 切替時の復帰がワンテンポ遅れます。
                        3. **大型添付プレビューのキャッシュ未実装**：シートを開くたびに再取得が発生しています。
                        """,
                        """
                        `Services/APIClient*.swift` dosyalarında 3 temel güvenilirlik açığı tespit edildi:

                        1. **401/502 hatalarında eşgüçlü olmayan yeniden denemeler**: Zaman aşımına uğrayan `POST` yazma istekleri otomatik olarak tekrar gönderiliyordu.
                        2. **Sabit 3 sn SSE yeniden bağlanma zamanlayıcısı**: Wi-Fi ve 5G arası geçişlerde toparlanma hissedilir şekilde gecikiyordu.
                        3. **Önbelleksiz ek önizlemeleri**: Büyük çıktılar her açılışta ağdan yeniden indiriliyordu.
                        """
                    ),
                    timestamp: isoAgo(minutes: 44)
                ),
                Self.userMsg(id: "c10-u3", step: 3, text: Self.t("按指数退避 + 仅对 GET 幂等请求重试来改第 1 点，第 2 点接入 NWPathMonitor 立即重连，第 3 点加 64MB LRU 缓存。", "第 1 點改為指數退避且僅針對 GET 冪等請求重試，第 2 點接入 NWPathMonitor 立即重連，第 3 點加上 64MB LRU 快取。", "Use exponential backoff on idempotent GETs for #1, NWPathMonitor instant reconnect for #2, and a 64MB LRU cache for #3.", "1 は冪等な GET のみ指数バックオフ、2 は NWPathMonitor で即時再接続、3 は 64MB の LRU キャッシュを入れて進めて。", "1. madde için yalnızca eşgüçlü GET'lerde üstel geri çekilme, 2. madde için NWPathMonitor ile anında yeniden bağlanma, 3. madde için de 64MB LRU önbellek uygula."), timestamp: isoAgo(minutes: 39)),
                Self.toolMsg(
                    id: "c10-t4",
                    step: 4,
                    tools: ["write_file", "edit_file", "run_command"],
                    thinking: Self.t("新建 RetryPolicy.swift 严格限定 GET/HEAD，更新 StreamWatcher 监听 NWPathMonitor，并在 mac99 远端执行无头 xcodebuild 校验。", "新建 RetryPolicy.swift 嚴格限定 GET/HEAD，更新 StreamWatcher 監聽 NWPathMonitor，並在 mac99 遠端執行無頭 xcodebuild 驗證。", "Creating RetryPolicy.swift scoped to GET/HEAD, wiring NWPathMonitor in StreamWatcher, and verifying headless xcodebuild.", "GET/HEAD 限定の RetryPolicy.swift を作成し、StreamWatcher へ NWPathMonitor を組み込んでビルド検証します。", "GET/HEAD ile sınırlı RetryPolicy.swift oluşturuluyor, StreamWatcher içine NWPathMonitor bağlanıyor ve başsız xcodebuild ile doğrulanıyor."),
                    thinkingDuration: "5.8s",
                    toolDetails: [
                        ["name": "write_file", "summary": "ios/Multigravity/Services/RetryPolicy.swift (+42)", "status": "done", "duration": "0.3s", "stepIndex": 4],
                        ["name": "edit_file", "summary": "ios/Multigravity/Services/StreamWatcher.swift (+24/-9)", "status": "done", "duration": "0.4s", "stepIndex": 4],
                        ["name": "run_command", "summary": "ssh mac99 xcodebuild -scheme Multigravity build", "status": "done", "duration": "14.2s", "stepIndex": 4]
                    ]
                ),
                Self.agentMsg(
                    id: "c10-a5",
                    step: 5,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t(
                        """
                        已完成改造并通过编译校验：

                        - `RetryPolicy.swift`：仅对 `GET` / `HEAD` 启用 `0.4s -> 0.8s -> 1.6s` 退避，`POST` 绝不自动重发。
                        - `StreamWatcher.swift`：监听 `NWPathMonitor` 网络切换，接口恢复后立即重连。
                        - `PreviewCache.swift`：接入 64MB `NSCache` 预览缓存。
                        """,
                        """
                        已完成改造並通過編譯驗證：

                        - `RetryPolicy.swift`：僅對 `GET` / `HEAD` 啟用 `0.4s -> 0.8s -> 1.6s` 退避，`POST` 絕不自動重送。
                        - `StreamWatcher.swift`：監聽 `NWPathMonitor` 網路切換，介面恢復後立即重連。
                        - `PreviewCache.swift`：接入 64MB `NSCache` 預覽快取。
                        """,
                        """
                        Implemented all three fixes and verified a clean build:

                        - `RetryPolicy.swift`: `0.4s -> 0.8s -> 1.6s` backoff strictly scoped to `GET` / `HEAD`.
                        - `StreamWatcher.swift`: `NWPathMonitor` triggers instant reconnect on interface handoff.
                        - `PreviewCache.swift`: Added 64MB `NSCache` artifact buffer.
                        """,
                        """
                        3 点の改修とビルド検証を完了しました：

                        - `RetryPolicy.swift`：`GET` / `HEAD` に限定して `0.4s -> 0.8s -> 1.6s` の指数バックオフを適用（`POST` は再送なし）。
                        - `StreamWatcher.swift`：`NWPathMonitor` で回線切替を検知し、SSE を即時再接続。
                        - `PreviewCache.swift`：64MB 上限の `NSCache` プレビューキャッシュを追加。
                        """,
                        """
                        Üç düzeltmenin tamamı uygulandı ve temiz derleme doğrulandı:

                        - `RetryPolicy.swift`: Yalnızca `GET` / `HEAD` için `0.4s -> 0.8s -> 1.6s` üstel geri çekilme eklendi; `POST` asla otomatik tekrarlanmaz.
                        - `StreamWatcher.swift`: `NWPathMonitor` ağ arayüzü değiştiğinde SSE akışını anında yeniden bağlar.
                        - `PreviewCache.swift`: 64MB sınırına sahip `NSCache` önizleme önbelleği eklendi.
                        """
                    ),
                    timestamp: isoAgo(minutes: 37)
                ),
                Self.userMsg(id: "c10-u6", step: 6, text: Self.t("再确认一下后台切回前台时，如果网关暂时不可达会不会连弹重复 Toast？", "再確認一下從背景切回前景時，如果閘道暫時無法連線會不會連續彈出重複 Toast？", "Double-check foreground resume won't spam duplicate error toasts if the gateway is unreachable.", "バックグラウンドから復帰したとき、ゲートウェイ未接続でも重複トーストが出ないか確認して。", "Uygulama arka plandan öne dönerken gateway geçici olarak ulaşılamazsa art arda tekrarlayan hata Toast'ları çıkmadığını da kontrol et."), timestamp: isoAgo(minutes: 31)),
                Self.agentMsg(
                    id: "c10-a7",
                    step: 7,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t("已加上 8 秒防抖窗口与 `lastErrorSignature` 去重，短时间内同一网关断连最多提示 1 次。本轮改动已合并至 PR `#412`。", "已加上 8 秒防抖視窗與 `lastErrorSignature` 去重，短時間內同一閘道中斷連線最多提示 1 次。本輪改動已合併至 PR `#412`。", "Added an 8s debounce window with `lastErrorSignature` deduplication so repeated failures surface at most once. Changes are merged in PR `#412`.", "8 秒のデバウンス窓と `lastErrorSignature` 重複排除を追加したため、短時間の連続切断でも通知は 1 回のみ表示されます。変更は PR `#412` にマージ済みです。", "8 saniyelik debounce penceresi ve `lastErrorSignature` tekilleştirmesi eklendi; aynı gateway kopması kısa sürede en fazla 1 kez bildirilir. Değişiklikler PR `#412` içinde birleştirildi."),
                    timestamp: isoAgo(minutes: 29)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 12),
            unread: false,
            pinned: false,
            modelId: "gemini-4-neon-high",
            modelName: "Gemini 4 Neon (High)",
            startedAt: isoAgo(minutes: 45),
            contextMeter: Self.meter(used: 238_400, maxTokens: 512_000, tps: 141.6, ttft: 4.9),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: Self.demoGitState(
                branch: "refactor/api-retry-backoff",
                ahead: 0,
                modifiedCount: 3,
                prTitle: "refactor(ios): exponential backoff retry + NWPathMonitor stream recovery",
                prNumber: 412,
                prState: "MERGED"
            ),
            changes: [
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/ios/Multigravity/Services/RetryPolicy.swift",
                    fileName: "ios/Multigravity/Services/RetryPolicy.swift",
                    actionType: "CREATE",
                    additions: 42,
                    deletions: 0,
                    diffLines: [
                        ("INSERT", "struct RetryPolicy {"),
                        ("INSERT", "    static func delay(forAttempt attempt: Int) -> TimeInterval {"),
                        ("INSERT", "        min(0.4 * pow(2.0, Double(attempt)), 3.2)"),
                        ("INSERT", "    }"),
                        ("INSERT", "}")
                    ]
                ),
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/ios/Multigravity/Services/StreamWatcher.swift",
                    fileName: "ios/Multigravity/Services/StreamWatcher.swift",
                    actionType: "MODIFY",
                    additions: 24,
                    deletions: 9,
                    diffLines: [
                        ("DELETE", "try? await Task.sleep(nanoseconds: 3_000_000_000)"),
                        ("INSERT", "pathMonitor.pathUpdateHandler = { [weak self] path in"),
                        ("INSERT", "    if path.status == .satisfied { self?.reconnectImmediately() }"),
                        ("INSERT", "}")
                    ]
                ),
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/ios/Multigravity/Services/PreviewCache.swift",
                    fileName: "ios/Multigravity/Services/PreviewCache.swift",
                    actionType: "MODIFY",
                    additions: 18,
                    deletions: 4,
                    diffLines: [
                        ("INSERT", "cache.totalCostLimit = 64 * 1024 * 1024"),
                        ("UNCHANGED", "return cache.object(forKey: key as NSString)")
                    ]
                )
            ],
            chapters: [
                ["startStepIndex": 0, "endStepIndexExclusive": 3, "title": Self.t("诊断重试与缓存痛点", "診斷重試與快取痛點", "Diagnose Retry & Cache Gaps", "リトライ＆キャッシュ課題の診断", "Yeniden Deneme ve Önbellek Teşhisi"), "generatedAt": isoAgo(minutes: 40)],
                ["startStepIndex": 3, "endStepIndexExclusive": 6, "title": Self.t("退避策略与 NWPathMonitor", "退避策略與 NWPathMonitor", "Backoff & NWPathMonitor", "指数バックオフと回線監視", "Üstel Geri Çekilme ve NWPathMonitor"), "generatedAt": isoAgo(minutes: 34)],
                ["startStepIndex": 6, "endStepIndexExclusive": 8, "title": Self.t("前台恢复防抖去重", "前景恢復防抖去重", "Foreground Toast Debounce", "復帰時トースト重複排除", "Ön Plan Bildirim Tekilleştirme"), "generatedAt": isoAgo(minutes: 28)]
            ]
        )

        // 4. Dynamic Workflow + Clickable Subagents
        let c11Workflow = Conversation(
            id: "demo-0011-workflow",
            title: Self.t("风控引擎发布前并行质量门禁", "風控引擎發布前並行品質把關", "Risk engine pre-release quality gates", "リスクエンジン本番前並列品質ゲート", "Risk motoru sürüm öncesi kalite kapıları", vi: "Kiểm định phát hành hệ thống rủi ro", ko: "리스크 엔진 출시 전 병렬 품질 게이트", ptBR: "Validação pré-release do Motor de Risco", ru: "Предрелизные проверки движка рисков", es: "Control de calidad previo del Motor de Riesgo", de: "Vorab-Qualitätsprüfung Risiko-Engine", fr: "Contrôles qualité pré-version du moteur de risque", id: "Gerbang kualitas pra-rilis mesin risiko", th: "ตรวจคุณภาพแบบขนานก่อนปล่อยระบบความเสี่ยง", it: "Controlli qualità pre-rilascio motore di rischio", pl: "Bramki jakości przed wydaniem silnika ryzyka", ar: "بوابات جودة ما قبل الإصدار لمحرك المخاطر", uk: "Паралельні ворота якості перед релізом рушія ризиків", he: "שערי איכות מקביליים לפני שחרור מנוע הסיכונים", ms: "Pintu Kualiti Prapelancaran Enjin Risiko"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("运行中", "執行中", "Running", "実行中", "Çalışıyor"),
            messages: [
                Self.userMsg(
                    id: "c11-u0",
                    step: 0,
                    text: Self.t("/workflow 并发跑一轮风控引擎发布前质量门禁：安全审计、P99 压测分析，以及自动补全边界单测。", "/workflow 並行跑一輪風控引擎發布前品質把關：安全稽核、P99 壓測分析，以及自動補齊邊界單元測試。", "/workflow Run pre-release quality gates on risk-engine in parallel: security audit, P99 profiling, and unit-test coverage.", "/workflow リリース前の品質ゲートをリスクエンジンで並列実行して：セキュリティ監査・P99 負荷解析・境界単体テストの自動補完。", "/workflow risk-engine üzerinde sürüm öncesi kalite kapılarını paralel çalıştır: güvenlik denetimi, P99 profilleme ve birim test kapsamı tamamlama."),
                    timestamp: isoAgo(minutes: 26),
                    slashCommands: [["name": "workflow", "description": Self.t("动态编排多阶段子代理流水线", "動態編排多階段子代理管線", "Orchestrate staged subagent pipelines", "複数段階のサブエージェントパイプラインを動的編成", "Çok aşamalı subagent iş akışı hatlarını dinamik orkestre eder")]]
                ),
                Message(
                    id: "c11-wf-1",
                    type: "workflow",
                    text: "",
                    toolCount: 1,
                    toolNames: ["run_workflow"],
                    stepIndex: 1,
                    model: "gemini-pro-orchestrator-neon",
                    modelName: "Orchestrator (Neon)",
                    timestamp: isoAgo(minutes: 25),
                    workflow: [
                        "description": Self.t("发版前并行门禁流水线：安全扫描 + 压测定位 -> 单测补全", "發布前並行品質管線：安全掃描 + 壓測定位 -> 單元測試補齊", "Pre-release parallel gate: security + profiling -> test authoring", "リリース前並列ゲート：セキュリティ監査＋負荷解析 → 単体テスト補完", "Sürüm öncesi paralel kapı: güvenlik + profilleme -> test yazımı"),
                        "scriptPath": "scripts/quality_gate_workflow.py",
                        "phases": [
                            [
                                "name": Self.t("Phase 1 · 深度审计与性能采样", "Phase 1 · 深度稽核與效能採樣", "Phase 1 · Security Audit & Profiling", "Phase 1 · セキュリティ監査＆性能プロファイリング", "Aşama 1 · Güvenlik Denetimi ve Profilleme"),
                                "status": "done",
                                "logs": [
                                    Self.t("[security-auditor] 参数化 SQL 与 RBAC 鉴权校验通过", "[security-auditor] 參數化 SQL 與 RBAC 權限驗證通過", "[security-auditor] Parameterized SQL & RBAC checks passed", "[security-auditor] パラメータ化 SQL と RBAC 認可チェック通過", "[security-auditor] Parametreli SQL ve RBAC kontrolleri geçti"),
                                    Self.t("[perf-profiler] EvaluateRiskBatch P99 = 18.4ms @ 500 QPS", "[perf-profiler] EvaluateRiskBatch P99 = 18.4ms @ 500 QPS", "[perf-profiler] EvaluateRiskBatch P99 = 18.4ms @ 500 QPS", "[perf-profiler] EvaluateRiskBatch P99 = 18.4ms @ 500 QPS", "[perf-profiler] EvaluateRiskBatch P99 = 18.4ms @ 500 QPS")
                                ],
                                "subagents": [
                                    [
                                        "conversationId": "demo-subagent-audit-1",
                                        "role": Self.t("安全审计：SQL 注入与越权", "安全稽核：SQL 注入與越權", "Security: SQL Injection & AuthZ", "セキュリティ監査：SQLi ＆ 認可", "Güvenlik: SQL Injection ve Yetkilendirme"),
                                        "typeName": "security-auditor",
                                        "modelTier": "pro",
                                        "status": "done",
                                        "stepCount": 3
                                    ],
                                    [
                                        "conversationId": "demo-subagent-perf-2",
                                        "role": Self.t("压测定位：P99 延迟火焰图", "壓測定位：P99 延遲火焰圖", "Profiling: P99 Flamegraph", "負荷解析：P99 フレームグラフ", "Profilleme: P99 Flamegraph"),
                                        "typeName": "perf-profiler",
                                        "modelTier": "flash",
                                        "status": "done",
                                        "stepCount": 3
                                    ]
                                ]
                            ],
                            [
                                "name": Self.t("Phase 2 · 回归单测自动补全", "Phase 2 · 迴歸單元測試自動補齊", "Phase 2 · Automated Test Coverage", "Phase 2 · 回帰単体テスト自動補完", "Aşama 2 · Otomatik Test Kapsamı"),
                                "status": "running",
                                "logs": [
                                    Self.t("[test-author] 正在写入 rule_eval_test.go 并运行 go test -race...", "[test-author] 正在寫入 rule_eval_test.go 並執行 go test -race...", "[test-author] Writing rule_eval_test.go and running go test -race...", "[test-author] rule_eval_test.go を作成し go test -race を実行中...", "[test-author] rule_eval_test.go yazılıyor ve go test -race çalıştırılıyor...")
                                ],
                                "subagents": [
                                    [
                                        "conversationId": "demo-subagent-live-3",
                                        "role": Self.t("生成表驱动边界单测并运行 -race", "生成表格驅動邊界單元測試並執行 -race", "Write table-driven tests & run -race", "テーブル駆動テスト生成＆ -race 実行", "Tablo tabanlı testler yaz ve -race çalıştır"),
                                        "typeName": "test-author",
                                        "modelTier": "inherit",
                                        "status": "running",
                                        "stepCount": 3
                                    ]
                                ]
                            ]
                        ],
                        "logs": [
                            Self.t("Phase 1 完成（2/2 子代理通过），正在推进 Phase 2...", "Phase 1 完成（2/2 子代理通過），正在推進 Phase 2...", "Phase 1 completed (2/2 passed); running Phase 2...", "Phase 1 完了（2/2 サブエージェント通過）、Phase 2 を進行中...", "Aşama 1 tamamlandı (2/2 geçti); Aşama 2 çalışıyor...")
                        ],
                        "status": "running",
                        "duration": Self.t("进行中 · 25秒", "進行中 · 25秒", "Running · 25s", "実行中 · 25秒", "Çalışıyor · 25 sn", vi: "25 giây", ko: "25초", ptBR: "25s", ru: "25с", es: "25s", de: "25s", fr: "25s", id: "25 dtk", th: "25 วิ", it: "25s", pl: "25s", ar: "25s", uk: "25с", he: "25s", ms: "25s")
                    ]
                ),
                Self.subagentMsg(
                    id: "c11-s2",
                    step: 2,
                    conversationId: "demo-subagent-audit-1",
                    role: Self.t("安全审计专员", "安全稽核專員", "Security Auditor", "セキュリティ監査担当", "Güvenlik Denetçisi"),
                    typeName: "security-auditor",
                    prompt: Self.t("检查 handlers/rule_eval.go 与 repo/score_store.go 的参数绑定与越权风险", "檢查 handlers/rule_eval.go 與 repo/score_store.go 的參數繫結與越權風險", "Inspect SQL parameter binding and AuthZ checks in handlers/rule_eval.go & repo/score_store.go", "handlers/rule_eval.go と repo/score_store.go の SQL パラメータバインドと認可漏れを検査", "handlers/rule_eval.go ve repo/score_store.go içindeki SQL parametre bağlama ve yetkilendirme kontrollerini incele"),
                    modelTier: "pro",
                    status: "completed",
                    stepCount: 3
                ),
                Self.subagentMsg(
                    id: "c11-s3",
                    step: 3,
                    conversationId: "demo-subagent-perf-2",
                    role: Self.t("性能压测专家", "效能壓測專家", "Perf Profiler", "性能プロファイラ", "Performans Profilleyicisi"),
                    typeName: "perf-profiler",
                    prompt: Self.t("分析 EvaluateRiskBatch 在 500 QPS 下的 CPU 热点与 GC 停顿", "分析 EvaluateRiskBatch 在 500 QPS 下的 CPU 熱點與 GC 停頓", "Profile EvaluateRiskBatch CPU hotspots & GC pauses at 500 QPS", "500 QPS 時の EvaluateRiskBatch の CPU ホットスポットと GC 停止時間を計測", "500 QPS altında EvaluateRiskBatch CPU sıcak noktalarını ve GC duraklamalarını profille"),
                    modelTier: "flash",
                    status: "completed",
                    stepCount: 3
                ),
                Self.subagentMsg(
                    id: "c11-s4",
                    step: 4,
                    conversationId: "demo-subagent-live-3",
                    role: Self.t("自动化测试工程师", "自動化測試工程師", "Test Engineer", "テスト自動化エンジニア", "Test Otomasyon Mühendisi"),
                    typeName: "test-author",
                    prompt: Self.t("根据发现的问题补全 rule_eval_test.go 并跑通并发检查", "根據發現的問題補齊 rule_eval_test.go 並通過並行檢查", "Extend rule_eval_test.go and verify with race detector", "指摘内容をもとに rule_eval_test.go を拡充しレース検出テストを実行", "rule_eval_test.go dosyasını genişlet ve yarış dedektörü ile doğrula"),
                    modelTier: "inherit",
                    status: "running",
                    stepCount: 3
                ),
                Self.agentMsg(
                    id: "c11-a5",
                    step: 5,
                    model: "gemini-pro-orchestrator-neon",
                    modelName: "Orchestrator (Neon)",
                    text: Self.t("Phase 1 两个并行子代理已完成分析并汇总了根因，点按上方任意子代理条目即可查看完整上下文；Phase 2 正在补齐表驱动单测并运行 `-race` 验证。", "Phase 1 兩名並行子代理已完成分析並彙整根因，點按上方任意子代理項目即可檢視完整上下文；Phase 2 正在補齊表格驅動單元測試並執行 `-race` 驗證。", "Phase 1 parallel subagents finished and reported root causes — tap any subagent row above to inspect its full transcript. Phase 2 is authoring table-driven tests and running `-race`.", "Phase 1 の並列サブエージェント 2 名が解析と原因特定を完了しました（上の各行をタップすると個別ログを確認できます）。現在 Phase 2 でテーブル駆動テスト追加と `-race` 検証を実行中です。", "Aşama 1 paralel subagent'ları analizi tamamlayıp kök nedenleri bildirdi — tam konuşma kaydını görmek için yukarıdaki herhangi bir subagent satırına dokunun. Aşama 2 şu anda tablo tabanlı testleri yazıp `-race` doğrulaması çalıştırıyor."),
                    timestamp: isoAgo(minutes: 21)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 15),
            unread: false,
            pinned: false,
            modelId: "gemini-pro-orchestrator-neon",
            modelName: "Orchestrator (Neon)",
            startedAt: isoAgo(minutes: 26),
            contextMeter: Self.meter(used: 164_200, maxTokens: 512_000, tps: 134.8, ttft: 5.4),
            swarm: nil,
            subagents: [
                [
                    "conversationId": "demo-subagent-audit-1",
                    "typeName": "security-auditor",
                    "role": Self.t("安全审计专员", "安全稽核專員", "Security Auditor", "セキュリティ監査担当", "Güvenlik Denetçisi"),
                    "prompt": Self.t("检查参数绑定与越权", "檢查參數繫結與越權", "Check parameter binding & AuthZ", "パラメータバインド＆認可チェック", "Parametre bağlama ve yetkilendirme kontrolü"),
                    "modelTier": "pro",
                    "stepIndex": 2,
                    "status": "completed",
                    "stepCount": 3,
                    "title": Self.t("安全扫描：SQL 注入与越权", "安全掃描：SQL 注入與越權", "Security Scan: SQL Injection & AuthZ", "セキュリティスキャン：SQLi ＆ 認可検証", "Güvenlik Taraması: SQL Injection ve Yetkilendirme", vi: "Quét bảo mật: SQL Injection & AuthZ", ko: "보안 스캔: SQL 인젝션 및 권한 검증", ptBR: "Varredura: SQL Injection e AuthZ", ru: "Проверка: SQL-инъекции и AuthZ", es: "Escaneo: SQL Injection y AuthZ", de: "Sicherheitsscan: SQLi & AuthZ", fr: "Audit sécurité : SQLi & AuthZ", id: "Pindai Keamanan: SQLi & AuthZ", th: "สแกนความปลอดภัย: SQLi และ AuthZ", it: "Scansione sicurezza: SQLi e AuthZ", pl: "Skan bezpieczeństwa: SQLi i AuthZ", ar: "فحص الأمان: SQL Injection وAuthZ", uk: "Сканування безпеки: SQL Injection та AuthZ", he: "סריקת אבטחה: SQL Injection ו-AuthZ", ms: "Imbasan Keselamatan: SQL Injection & AuthZ")
                ],
                [
                    "conversationId": "demo-subagent-perf-2",
                    "typeName": "perf-profiler",
                    "role": Self.t("性能压测专家", "效能壓測專家", "Perf Profiler", "性能プロファイラ", "Performans Profilleyicisi"),
                    "prompt": Self.t("分析 500 QPS 火焰图", "分析 500 QPS 火焰圖", "Profile 500 QPS flamegraph", "500 QPS フレームグラフ解析", "500 QPS flamegraph profilleme"),
                    "modelTier": "flash",
                    "stepIndex": 3,
                    "status": "completed",
                    "stepCount": 3,
                    "title": Self.t("压测分析：P99 延迟定位", "壓測分析：P99 延遲定位", "Load Profile: P99 Latency Hotspots", "負荷解析：P99 レイテンシ特定", "Yük Profili: P99 Gecikme Darboğazları", vi: "Đo tải: Điểm nghẽn độ trễ P99", ko: "부하 분석: P99 지연 병목 추적", ptBR: "Perfil de carga: gargalos P99", ru: "Нагрузка: узкие места P99", es: "Carga: cuellos de botella P99", de: "Lastprofil: P99-Latenz-Hotspots", fr: "Charge : pics de latence P99", id: "Profil Beban: Bottleneck Latensi P99", th: "วิเคราะห์โหลด: จุดคอขวด P99", it: "Carico: picchi di latenza P99", pl: "Obciążenie: wąskie gardła P99", ar: "تحليل الحمل: بؤر زمن استجابة P99", uk: "Аналіз навантаження: вузькі місця затримки P99", he: "ניתוח עומסים: צווארי בקבוק בשיהוי P99", ms: "Profil Beban: Titik Panas Kependaman P99")
                ],
                [
                    "conversationId": "demo-subagent-live-3",
                    "typeName": "test-author",
                    "role": Self.t("自动化测试工程师", "自動化測試工程師", "Test Engineer", "テスト自動化エンジニア", "Test Otomasyon Mühendisi"),
                    "prompt": Self.t("补全边界单测", "補齊邊界單元測試", "Write edge-case tests", "境界値単体テスト補完", "Uç durum testlerini yaz"),
                    "modelTier": "inherit",
                    "stepIndex": 4,
                    "status": "running",
                    "stepCount": 3,
                    "title": Self.t("边界单测自动补全", "邊界單元測試自動補齊", "Edge-Case Unit Test Authoring", "境界値ユニットテスト自動補完", "Uç Durum Birim Testi Yazımı", vi: "Tự động viết unit test biên", ko: "경계값 단위 테스트 자동 작성", ptBR: "Testes unitários de casos de borda", ru: "Юнит-тесты для крайних случаев", es: "Pruebas unitarias de casos límite", de: "Unit-Tests für Grenzfälle", fr: "Tests unitaires des cas limites", id: "Penulisan Unit Test Kasus Tepi", th: "เขียน Unit Test กรณีขอบเขตอัตโนมัติ", it: "Test unitari per casi limite", pl: "Testy jednostkowe przypadków brzegowych", ar: "كتابة اختبارات الوحدة للحالات الحدية", uk: "Юніт-тести для граничних випадків", he: "כתיבת בדיקות יחידה למקרי קצה", ms: "Penulisan Ujian Unit Kes Sempadan")
                ]
            ],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 5. Active Swarm 4-Tab Collaboration (/teamwork — activates SwarmBannerView + Hive Pixel Bees!)
        let c12Swarm = Conversation(
            id: "demo-0012-swarm",
            title: Self.t("离线草稿冲突三路合并", "離線草稿衝突三路合併", "Offline draft 3-way conflict merge", "オフライン下書きの3-way競合マージ", "Çevrimdışı taslak 3 yönlü çakışma birleştirme", vi: "Hợp nhất xung đột 3 chiều cho bản nháp ngoại tuyến", ko: "오프라인 임시 저장 3-way 충돌 병합", ptBR: "Mesclagem de conflito de 3 vias do rascunho offline", ru: "Трёхстороннее слияние офлайн-черновика", es: "Fusión de 3 vías para borradores sin conexión", de: "3-Wege-Merge für Offline-Entwürfe", fr: "Fusion 3 voies des brouillons hors ligne", id: "Gabung konflik 3 arah draf offline", th: "ผสานความขัดแย้งฉบับร่างออฟไลน์แบบ 3 ทาง", it: "Merge a 3 vie per bozze offline", pl: "Trójstronne scalanie konfliktów szkiców offline", ar: "دمج ثلاثي لتعارضات المسودة دون اتصال", uk: "Тристороннє злиття конфліктів офлайн-чернетки", he: "מיזוג תלת-כיווני לקונפליקטים בטיוטה לא מקוונת", ms: "Gabungan 3 Hala Konflik Draf Luar Talian"),
            workspaceName: "Multigravity",
            workspaceUri: "file:///Users/demo/Projects/antigravity-mobile",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("运行中", "執行中", "Running", "実行中", "Çalışıyor"),
            messages: [
                Self.userMsg(
                    id: "c12-u0",
                    step: 0,
                    text: Self.t("/teamwork 组建小队并行推进「离线草稿冲突合并」：后端加 CAS 乐观锁、iOS 补三路合并提示条、独立验证并发边界，所有进展同步到 Swarm 公告板。", "/teamwork 組建小隊並行推進「離線草稿衝突合併」：後端加入 CAS 樂觀鎖、iOS 補齊三路合併提示條、獨立驗證並行邊界，所有進展同步到 Swarm 公告板。", "/teamwork Spin up a swarm for offline draft 3-way conflict merging: Go CAS versioning, iOS merge banner, and independent race verification on the shared board.", "/teamwork 「オフライン下書き 3-way 競合マージ」をスウォーム並列開発して：Go 楽観ロック、iOS マージバナー、並行競合テストを共有ボード連携で進めて。", "/teamwork Çevrimdışı taslak 3 yönlü çakışma birleştirme için bir Swarm ekibi kur: Go CAS sürümleme, iOS birleştirme çubuğu ve paylaşımlı panoda bağımsız yarış doğrulaması."),
                    timestamp: isoAgo(minutes: 18),
                    slashCommands: [["name": "teamwork", "description": Self.t("组建多代理协同团队与共享公告板", "組建多代理協同團隊與共享公告板", "Coordinate multiple agents via shared board", "共有ボードで複数エージェントを並列協調", "Paylaşımlı pano üzerinden birden fazla agent'ı koordine eder")]]
                ),
                Self.toolMsg(
                    id: "c12-t1",
                    step: 1,
                    tools: ["swarm", "post_message", "read_board"],
                    thinking: Self.t("按模块边界拆分 3 名并行 Worker：@backend 负责 Go 乐观锁，@ios-ui 负责 SwiftUI 三路合并，@verifier 负责交叉审校与 -race 验证。", "按模組邊界拆分 3 名並行 Worker：@backend 負責 Go 樂觀鎖，@ios-ui 負責 SwiftUI 三路合併，@verifier 負責交叉審查與 -race 驗證。", "Splitting work across 3 isolated workers: @backend (Go CAS), @ios-ui (SwiftUI 3-way merge), and @verifier (cross-review & -race).", "責務を 3 名のワーカーに分割します：@backend（Go 楽観ロック）、@ios-ui（SwiftUI マージ UI）、@verifier（相互レビュー＆レース検証）。", "İş 3 izole worker'a bölünüyor: @backend (Go CAS), @ios-ui (SwiftUI 3 yönlü birleştirme) ve @verifier (çapraz inceleme ve -race)."),
                    thinkingDuration: "5.7s",
                    toolDetails: [
                        ["name": "swarm", "summary": "add backend (gemini-4-neon-high, share)", "status": "done", "duration": "0.8s", "stepIndex": 1],
                        ["name": "swarm", "summary": "add ios-ui (claude-opus-5-5-high, share)", "status": "done", "duration": "0.7s", "stepIndex": 1],
                        ["name": "swarm", "summary": "add verifier (gemini-4-hydrogen-high, inherit)", "status": "done", "duration": "0.6s", "stepIndex": 1],
                        ["name": "read_board", "summary": "seq 1..6 (4 active members)", "status": "done", "duration": "0.2s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c12-a2",
                    step: 2,
                    model: "gemini-pro-orchestrator-neon",
                    modelName: "Orchestrator (Neon)",
                    text: Self.t(
                        """
                        已组建 **4-Agent Swarm 协同小队**，各成员正在独立 worktree 并行推进：

                        - **`@backend`（Gemini 4 Neon · High）**：已完成 `/api/v1/drafts` 的 `version` CAS 校验与 `409 Conflict` 快照响应，正在补齐并发压测。
                        - **`@ios-ui`（Claude Opus 5.5 · High）**：正在打磨 `DraftStore.mergeRemote` 三路合并与断连草稿本地持久化，确保未发长文零丢失。
                        - **`@verifier`（Gemini 4 Hydrogen · High）**：已审校网关补丁，等待 iOS 编译通过后合流终验 PR `#418`。

                        顶部蜂群状态栏实时同步各成员状态，点按即可展开蜂巢视图、依赖星图与共享公告板。
                        """,
                        """
                        已組建 **4-Agent Swarm 協同小隊**，各成員正在獨立 worktree 並行推進：

                        - **`@backend`（Gemini 4 Neon · High）**：已完成 `/api/v1/drafts` 的 `version` CAS 驗證與 `409 Conflict` 快照回應，正在補齊並行壓測。
                        - **`@ios-ui`（Claude Opus 5.5 · High）**：正在優化 `DraftStore.mergeRemote` 三路合併與斷線草稿本機持久化，確保未傳送長文零遺失。
                        - **`@verifier`（Gemini 4 Hydrogen · High）**：已審查閘道補丁，等待 iOS 編譯通過後匯合終驗 PR `#418`。

                        頂部蜂群狀態列即時同步各成員狀態，點按即可展開蜂巢檢視、依賴星圖與共享公告板。
                        """,
                        """
                        Spun up a **4-agent Swarm** working in isolated worktrees on the shared board:

                        - **`@backend` (Gemini 4 Neon · High)**: Landed `/api/v1/drafts` optimistic `version` CAS & `409 Conflict` snapshots; finalizing race stress tests.
                        - **`@ios-ui` (Claude Opus 5.5 · High)**: Wiring `DraftStore.mergeRemote` 3-way merge & local persistence so unsent drafts never drop on reconnect.
                        - **`@verifier` (Gemini 4 Hydrogen · High)**: Approved the Go patch; standing by to run cross-platform verification for PR `#418`.

                        Tap the live Swarm banner above to inspect the Hive bees, dependency graph, and live message board.
                        """,
                        """
                        **4 名の Swarm チーム**を独立ワークツリーで起動し、共有ボード上で並列進行中です：

                        - **`@backend`（Gemini 4 Neon · High）**：`/api/v1/drafts` の `version` 楽観ロックと `409 Conflict` スナップショット返却を実装済み。並行ストレステスト実行中。
                        - **`@ios-ui`（Claude Opus 5.5 · High）**：`DraftStore.mergeRemote` の 3-way マージと未送信下書きのローカル永続化を仕上げ中。
                        - **`@verifier`（Gemini 4 Hydrogen · High）**：Go パッチをレビュー承認済み。iOS ビルド通過後に PR `#418` を最終検証します。

                        上部のスウォームバナーをタップすると、ハイブ稼働状況・依存グラフ・共有ボードをリアルタイムで確認できます。
                        """,
                        """
                        Paylaşımlı panoda izole worktree'lerde çalışan **4 Agent'lı Swarm** ekibi kuruldu:

                        - **`@backend` (Gemini 4 Neon · High)**: `/api/v1/drafts` için iyimser `version` CAS ve `409 Conflict` anlık görüntü desteğini tamamladı; yarış stres testlerini bitiriyor.
                        - **`@ios-ui` (Claude Opus 5.5 · High)**: Gönderilmemiş uzun taslakların bağlantı kopmalarında kaybolmaması için `DraftStore.mergeRemote` 3 yönlü birleştirme ve yerel kalıcılık üzerinde çalışıyor.
                        - **`@verifier` (Gemini 4 Hydrogen · High)**: Go yamasını onayladı; PR `#418` için çapraz platform nihai doğrulamaya hazır bekliyor.

                        Kovan görünümünü, bağımlılık grafiğini ve canlı mesaj panosunu görmek için yukarıdaki Swarm çubuğuna dokunun.
                        """
                    ),
                    timestamp: isoAgo(minutes: 3)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 3),
            unread: false,
            pinned: false,
            modelId: "gemini-pro-orchestrator-neon",
            modelName: "Orchestrator (Neon)",
            startedAt: isoAgo(minutes: 18),
            contextMeter: Self.meter(used: 194_800, maxTokens: 512_000, tps: 139.4, ttft: 6.1),
            swarm: Self.initialSwarmSnapshot(minutesAgo: 3),
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: Self.demoGitState(
                branch: "feat/swarm-draft-merge",
                ahead: 3,
                modifiedCount: 2,
                prTitle: "feat(drafts): optimistic concurrency merge for mobile offline drafts",
                prNumber: 418,
                prState: "OPEN"
            ),
            changes: [
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/ios/Multigravity/Models/DraftStore.swift",
                    fileName: "ios/Multigravity/Models/DraftStore.swift",
                    actionType: "MODIFY",
                    additions: 31,
                    deletions: 7,
                    diffLines: [
                        ("INSERT", "func mergeRemote(_ remote: DraftSnapshot, local: DraftSnapshot) -> DraftMergeResult {"),
                        ("INSERT", "    if remote.version <= local.baseVersion { return .keepLocal(local) }"),
                        ("INSERT", "    return .conflict(local: local, server: remote)"),
                        ("INSERT", "}")
                    ]
                ),
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/internal/proxy/drafts_cas.go",
                    fileName: "internal/proxy/drafts_cas.go",
                    actionType: "CREATE",
                    additions: 58,
                    deletions: 0,
                    diffLines: [
                        ("INSERT", "if req.BaseVersion < current.Version {"),
                        ("INSERT", "    writeJSON(w, http.StatusConflict, current)"),
                        ("INSERT", "    return"),
                        ("INSERT", "}")
                    ]
                )
            ],
            chapters: []
        )

        // 6. Error & Retry Recovery
        let c02Login500 = Conversation(
            id: "demo-0002-login-500",
            title: Self.t("登录接口 500 错误排查", "登入 API 500 錯誤查修", "Auth login 500 incident triage", "ログインAPI 500エラー調査", "Giriş API 500 hata analizi", vi: "Điều tra lỗi 500 API đăng nhập", ko: "로그인 API 500 오류 원인 분석", ptBR: "Triagem do erro 500 no login", ru: "Разбор ошибки 500 при входе", es: "Diagnóstico de error 500 en login", de: "Login-API 500 Fehleranalyse", fr: "Diagnostic erreur 500 à la connexion", id: "Analisis error 500 API login", th: "วิเคราะห์ข้อผิดพลาด 500 ของ API ล็อกอิน", it: "Diagnosi errore 500 API login", pl: "Diagnostyka błędu 500 API logowania", ar: "تشخيص خطأ 500 لواجهة تسجيل الدخول", uk: "Діагностика помилки 500 в API входу", he: "אבחון שגיאת 500 ב-API ההתחברות", ms: "Diagnosis Ralat 500 API Log Masuk"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_ERROR",
            duration: Self.t("7秒", "7秒", "7s", "7秒", "7 sn"),
            messages: [
                Self.userMsg(
                    id: "c02-u0",
                    step: 0,
                    text: Self.t("线上 `/api/v2/auth/login` 在高峰期偶发 HTTP 500，日志里报错 `context deadline exceeded` 和 `pq: sorry, too many clients already`，帮我查下连接池配置。", "線上 `/api/v2/auth/login` 在尖峰時段偶發 HTTP 500，日誌報錯 `context deadline exceeded` 與 `pq: sorry, too many clients already`，幫我查一下連線池設定。", "Production `/api/v2/auth/login` intermittently returns HTTP 500 with `context deadline exceeded` and `pq: sorry, too many clients already`. Check pool config.", "本番の `/api/v2/auth/login` でピーク時に HTTP 500 が断続発生中。ログに `context deadline exceeded` と `pq: sorry, too many clients already` が出てるのでコネクションプール設定を調べて。", "Üretimdeki `/api/v2/auth/login` uç noktası yoğun saatlerde aralıklı HTTP 500 dönüyor; günlüklerde `context deadline exceeded` ve `pq: sorry, too many clients already` hataları var. Bağlantı havuzu yapılandırmasını kontrol et."),
                    timestamp: isoAgo(minutes: 28)
                ),
                Self.toolMsg(
                    id: "c02-t1",
                    step: 1,
                    tools: ["grep_search", "read_file", "call_mcp_tool"],
                    thinking: Self.t("检索 session_store 初始化参数并通过 postgres-prod MCP 探测当前连接上限。", "搜尋 session_store 初始化參數並透過 postgres-prod MCP 探測目前連線上限。", "Checking session_store pool initialization and probing staging Postgres max_connections via MCP.", "session_store のプール設定を検索し、postgres-prod MCP で最大接続数を確認します。", "session_store havuz başlatma parametreleri inceleniyor ve MCP üzerinden staging Postgres max_connections değeri sorgulanıyor."),
                    thinkingDuration: "3.9s",
                    toolDetails: [
                        ["name": "grep_search", "summary": "SetMaxOpenConns|create_pool in internal/auth/", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "read_file", "summary": "internal/auth/session_store.go (L18-L64)", "status": "done", "duration": "0.1s", "stepIndex": 1],
                        ["name": "call_mcp_tool", "summary": "postgres-prod: query (SHOW max_connections)", "status": "error", "duration": "5.0s", "stepIndex": 1]
                    ]
                ),
                Self.errorMsg(
                    id: "c02-e2",
                    step: 2,
                    text: Self.t("连接远程风控测试库执行 `SHOW max_connections` 超时（已重试 3/3 次）：Postgres 连接池瞬时占满导致探针握手失败，你可以点击下方 **继续 (Continue)** 让我按本地代码分析完成修复补丁。", "連線遠端風控測試資料庫執行 `SHOW max_connections` 逾時（已重試 3/3 次）：Postgres 連線池瞬時佔滿導致探針握手失敗，你可以點擊下方 **繼續 (Continue)** 讓我依據本機程式碼分析完成修復補丁。", "Timed out connecting to remote staging DB for `SHOW max_connections` (3/3 retries): pool saturation blocked health probes. Tap **Continue** below to apply the local pool fix.", "ステージング DB への `SHOW max_connections` 実行がタイムアウトしました（リトライ 3/3 回）：Postgres 接続プール飽和でヘルスプローブがブロックされています。下の **Continue** をタップするとローカルのコード解析ベースで修正パッチを適用します。", "Uzak staging veritabanında `SHOW max_connections` çalıştırılırken zaman aşımı oluştu (3/3 deneme): havuz doluluğu sağlık sondalarını engelledi. Yerel kod analizine göre havuz düzeltme yamasını uygulamak için aşağıdaki **Devam Et** düğmesine dokunun."),
                    attempts: 3,
                    max: 3,
                    errorKind: "network_timeout",
                    isOverflow: false
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 21),
            unread: false,
            pinned: false,
            modelId: "claude-opus-5-5-high",
            modelName: "Claude Opus 5.5 (High)",
            startedAt: isoAgo(minutes: 28),
            contextMeter: Self.meter(used: 62_400, maxTokens: 200_000, tps: 68.2, ttft: 3.7),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 7. Interactive Multi-Question ask_question
        let c03Migration = Conversation(
            id: "demo-0003-migration",
            title: Self.t("订单表无锁复合索引迁移评审", "訂單資料表無鎖複合索引遷移評審", "Zero-downtime orders index migration", "ordersテーブル無停止複合インデックス移行", "Kesintisiz sipariş tablosu bileşik indeks geçişi", vi: "Di chuyển chỉ mục bảng đơn hàng không gián đoạn", ko: "무중단 주문 테이블 인덱스 마이그레이션", ptBR: "Migração sem inatividade de índice de pedidos", ru: "Миграция индекса заказов без простоя", es: "Migración sin cortes de índice de pedidos", de: "Zero-Downtime-Indexmigration für Bestellungen", fr: "Migration d'index commandes sans coupure", id: "Migrasi indeks tabel pesanan tanpa downtime", th: "ย้ายดัชนีตารางคำสั่งซื้อแบบไม่หยุดระบบ", it: "Migrazione indice ordini senza downtime", pl: "Bezzastojowa migracja indeksu zamówień", ar: "مراجعة ترحيل فهرس الطلبات دون توقف", uk: "Огляд міграції індексу замовлень без простою", he: "סקירת מיגרציית אינדקס הזמנות ללא השבתה", ms: "Semakan Migrasi Indeks Pesanan Tanpa Masa Henti"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("等待确认", "等待確認", "Needs Input", "確認待ち", "Onay Bekliyor"),
            messages: [
                Self.userMsg(
                    id: "c03-u0",
                    step: 0,
                    text: Self.t("`orders` 表目前有 1.8 亿行，要在生产环境加上 `(created_at DESC, status)` 复合索引并迁移历史状态，帮我评估停机窗口和回滚方案。", "`orders` 資料表目前有 1.8 億筆資料，要在正式環境加上 `(created_at DESC, status)` 複合索引並遷移歷史狀態，幫我評估停機視窗與回滾方案。", "The `orders` table has 180M rows. Plan a zero-downtime migration adding `(created_at DESC, status)` plus rollback safeguards.", "`orders` テーブルが 1.8 億行あります。本番無停止で `(created_at DESC, status)` 複合インデックスを追加し履歴ステータスもバックフィルしたい。ダウンタイムとロールバック方針を評価して。", "`orders` tablosunda 180 milyon satır var. `(created_at DESC, status)` bileşik indeksini kesintisiz ekleyecek geçiş planını ve geri alma güvencelerini hazırla."),
                    timestamp: isoAgo(minutes: 33)
                ),
                Self.toolMsg(
                    id: "c03-t1",
                    step: 1,
                    tools: ["read_file", "call_mcp_tool", "ask_question"],
                    thinking: Self.t("检查已有迁移脚本版本与当前索引分布，确认无锁建索引与历史回填并发度需与用户拍板。", "檢查現有遷移腳本版本與目前索引分布，確認無鎖建索引與歷史回填並行度需先與使用者確認。", "Inspecting existing migration history and index cardinality; preparing 3 rollout decisions for confirmation.", "既存マイグレーション履歴とインデックス構成を確認し、本番適用方針の 3 点をユーザーに確認します。", "Mevcut geçiş geçmişi ve indeks kardinalitesi inceleniyor; onayınız için 3 yayın kararı hazırlanıyor."),
                    thinkingDuration: "4.8s",
                    toolDetails: [
                        ["name": "read_file", "summary": "migrations/0018_orders_status.sql", "status": "done", "duration": "0.1s", "stepIndex": 1],
                        ["name": "call_mcp_tool", "summary": "postgres-prod: describe_table (orders)", "status": "done", "duration": "0.6s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c03-a2",
                    step: 2,
                    model: "gemini-4-carbon-high",
                    modelName: "Gemini 4 Carbon (High)",
                    text: Self.t("我已梳理好建索引与状态回填方案，在生成最终生产 SQL 之前，需要你确认 3 个上线策略（支持多选和底部补充说明）：", "我已整理好建立索引與狀態回填方案，在生成最終正式環境 SQL 之前，需要你確認 3 項上線策略（支援複選與底部補充說明）：", "I prepared the indexing and backfill strategy. Please confirm 3 rollout choices below before I generate the final production SQL:", "インデックス作成とバックフィル計画を整理しました。最終的な本番 SQL を生成する前に、以下の 3 つのリリース方針を確認してください（複数選択・自由記述に対応）：", "İndeksleme ve geçmiş veri doldurma stratejisini hazırladım. Nihai üretim SQL'ini üretmeden önce aşağıdaki 3 geçiş seçeneğini onaylayın:"),
                    timestamp: isoAgo(minutes: 31)
                )
            ],
            pendingInteraction: [
                "type": "ask_question",
                "trajectoryId": "demo-0003-migration",
                "stepIndex": 2,
                "title": Self.t("确认生产数据库迁移策略", "確認正式資料庫遷移策略", "Confirm Production Migration Strategy", "本番 DB マイグレーション方針の確認", "Üretim Veritabanı Geçiş Stratejisini Onayla"),
                "description": Self.t("请逐项选择线上执行的并发控制与回滚方式", "請逐項選擇線上執行的並行控制與回滾方式", "Select concurrency limits and rollback safeguards", "同時実行制御とロールバック保護ポリシーを選択してください", "Eşzamanlılık sınırlarını ve geri alma güvencelerini seçin"),
                "questions": [
                    [
                        "question": Self.t("第 1 题（单选）：主表 1.8 亿行建议采用哪种方式创建索引？", "第 1 題（單選）：主資料表 1.8 億筆資料建議採用哪種方式建立索引？", "Question 1 (Single): How should we create the index on 180M rows?", "質問 1（単一選択）：1.8 億行テーブルのインデックス作成方式はどれにしますか？", "Soru 1 (Tekli): 180 milyon satırlık ana tabloda indeks nasıl oluşturulmalı?"),
                        "isMultiSelect": false,
                        "defaultOptionId": "q1-concurrent",
                        "hasWriteIn": true,
                        "writeInLabel": Self.t("其他指定窗口时间", "其他指定維護時段", "Custom maintenance window", "その他のメンテナンス時間帯を指定", "Özel bakım penceresi"),
                        "writeInPlaceholder": Self.t("例如：凌晨 03:00 执行并限流...", "例如：凌晨 03:00 執行並限速...", "e.g. Run at 03:00 UTC with rate limit...", "例：深夜 03:00 JST にレート制限付きで実行...", "Örn. 03:00 TRT'de hız limitiyle çalıştır..."),
                        "options": [
                            ["id": "q1-concurrent", "text": Self.t("CREATE INDEX CONCURRENTLY 无锁并发建索引（推荐）", "CREATE INDEX CONCURRENTLY 無鎖並行建立索引（推薦）", "CREATE INDEX CONCURRENTLY (Recommended)", "CREATE INDEX CONCURRENTLY 無停止並列作成（推奨）", "CREATE INDEX CONCURRENTLY ile kilitsiz (Önerilen)")],
                            ["id": "q1-shadow", "text": Self.t("gh-ost 影子表双写切换", "gh-ost 影子資料表雙寫切換", "Shadow-table swap via gh-ost", "gh-ost シャドウテーブル切替", "gh-ost ile gölge tablo değişimi")],
                            ["id": "q1-window", "text": Self.t("申请凌晨低峰期只读窗口快速构建", "申請凌晨離峰時段唯讀視窗快速建置", "Schedule off-peak read-only window", "深夜低負荷帯の読み取り専用ウィンドウで高速構築", "Gece düşük trafikte salt okunur pencere planla")]
                        ]
                    ],
                    [
                        "question": Self.t("第 2 题（多选）：回滚与发布前检查需要包含哪些安全守卫？", "第 2 題（複選）：回滾與發布前檢查需要包含哪些安全防護？", "Question 2 (Multi): Which pre-flight & rollback safeguards should be included?", "質問 2（複数選択）：リリース前チェックとロールバック保護に何を含めますか？", "Soru 2 (Çoklu): Yayın öncesi ve geri alma güvenceleri neleri kapsamalı?"),
                        "isMultiSelect": true,
                        "options": [
                            ["id": "q2-snapshot", "text": Self.t("迁移前自动创建 RDS 只读快照", "遷移前自動建立 RDS 唯讀快照", "Take RDS snapshot before migration", "移行前に RDS スナップショットを自動取得", "Geçiş öncesi otomatik RDS anlık görüntüsü al")],
                            ["id": "q2-rollback-sql", "text": Self.t("随发布单附带 DROP INDEX 回滚脚本", "隨發布單附帶 DROP INDEX 回滾腳本", "Bundle reversible DROP INDEX rollback SQL", "リリース手順に DROP INDEX ロールバック SQL を同梱", "Sürüm paketine DROP INDEX geri alma SQL'i ekle")],
                            ["id": "q2-dryrun", "text": Self.t("先在灰度库回放近 24 小时慢 SQL", "先在預發布環境重放近 24 小時慢 SQL", "Replay last 24h slow queries on staging", "ステージングで直近 24 時間のスロークエリを再生検証", "Son 24 saatin yavaş sorgularını staging'de tekrar oynat")]
                        ]
                    ],
                    [
                        "question": Self.t("第 3 题（单选）：历史 status 空值回填批次大小设为多少？", "第 3 題（單選）：歷史 status 空值回填批次大小設為多少？", "Question 3 (Single): Backfill batch size for legacy null status rows?", "質問 3（単一選択）：過去の NULL ステータス埋め戻しバッチサイズは？", "Soru 3 (Tekli): Eski NULL status satırları için toplu güncelleme boyutu ne olsun?"),
                        "isMultiSelect": false,
                        "defaultOptionId": "q3-5k",
                        "options": [
                            ["id": "q3-5k", "text": Self.t("每批 5,000 行，批间休眠 100ms（平滑 IO）", "每批 5,000 筆，批間休眠 100ms（平滑 I/O）", "5,000 rows/batch with 100ms sleep (smooth I/O)", "5,000 行 / バッチ・100ms 待機（I/O 平準化）", "Parti başına 5.000 satır, 100ms bekleme (dengeli I/O)")],
                            ["id": "q3-20k", "text": Self.t("每批 20,000 行，限速主从延迟 < 500ms", "每批 20,000 筆，限速主從延遲 < 500ms", "20,000 rows/batch capped at <500ms replica lag", "20,000 行 / バッチ・レプリカ遅延 < 500ms 制御", "Parti başına 20.000 satır, <500ms replika gecikme sınırı")]
                        ]
                    ]
                ]
            ],
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 25),
            unread: false,
            pinned: false,
            modelId: "gemini-4-carbon-high",
            modelName: "Gemini 4 Carbon (High)",
            startedAt: isoAgo(minutes: 33),
            contextMeter: Self.meter(used: 148_500, maxTokens: 512_000, tps: 118.4, ttft: 5.8),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 8. Data Report: Unread + Attached CSV/MD + Inline Chart PNG + 4-page PDF
        let c04Sales = Conversation(
            id: "demo-0004-sales",
            title: Self.t("Q3 区域经营分析与汇报 PDF", "Q3 區域營運分析與簡報 PDF", "Q3 regional revenue report & PDF", "Q3 エリア別売上分析と経営陣向けPDF", "Q3 bölgesel gelir raporu ve PDF", vi: "Báo cáo doanh thu khu vực Q3 & PDF", ko: "Q3 지역별 매출 분석 및 PDF 보고서", ptBR: "Relatório regional Q3 e PDF", ru: "Региональный отчёт Q3 и PDF", es: "Informe regional de ingresos Q3 y PDF", de: "Q3-Regionalumsatzbericht & PDF", fr: "Rapport revenus régionaux T3 et PDF", id: "Laporan pendapatan regional Q3 & PDF", th: "รายงานรายได้รายภูมิภาค Q3 และ PDF", it: "Report ricavi regionali Q3 e PDF", pl: "Raport przychodów regionalnych Q3 i PDF", ar: "تقرير الإيرادات الإقليمية للربع الثالث وPDF", uk: "Звіт про регіональний дохід за Q3 і PDF", he: "דוח הכנסות אזוריות לרבעון 3 ו-PDF", ms: "Laporan Hasil Serantau S3 & PDF"),
            workspaceName: Self.t("数据分析台", "資料分析中心", "Analytics Hub", "データ分析ハブ", "Veri Analiz Merkezi", vi: "Trung tâm Phân tích", ko: "데이터 분석 허브", ptBR: "Central de Análise", ru: "Центр аналитики", es: "Centro de Análisis", de: "Analyse-Hub", fr: "Centre analytique", id: "Pusat Analitik", th: "ศูนย์วิเคราะห์ข้อมูล", it: "Hub analitico", pl: "Centrum analityczne", ar: "مركز التحليلات", uk: "Центр аналітики", he: "מרכז אנליטיקה", ms: "Hab Analitik"),
            workspaceUri: "file:///Users/demo/Projects/data-analytics",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("19秒", "19秒", "19s", "19秒", "19 sn"),
            messages: [
                Self.userMsg(
                    id: "c04-u0",
                    step: 0,
                    text: Self.t(
                        """
                        📎 附件（已上传到本机，可直接读取）：
                        - [销售数据.csv](file:///Users/demo/Documents/销售数据.csv) (512 B)
                        - [会议纪要.md](file:///Users/demo/Documents/会议纪要.md) (1.1 KB)

                        请基于这两份原始数据，对比 Q1-Q3 华东/华南/华北收入趋势，配一张可视化柱状图，并输出一份可直接给管理层汇报的 4 页 PDF 报告。
                        """,
                        """
                        📎 附件（已上傳至本機，可直接讀取）：
                        - [銷售資料.csv](file:///Users/demo/Documents/銷售資料.csv) (512 B)
                        - [會議紀錄.md](file:///Users/demo/Documents/會議紀錄.md) (1.1 KB)

                        請依據這兩份原始資料，比較 Q1-Q3 北部／中部／南部區域營收趨勢，配一張視覺化長條圖，並輸出一份可直接向管理層簡報的 4 頁 PDF 報告。
                        """,
                        """
                        📎 Attachments (uploaded locally):
                        - [sales_q3.csv](file:///Users/demo/Documents/sales_q3.csv) (512 B)
                        - [meeting_notes.md](file:///Users/demo/Documents/meeting_notes.md) (1.1 KB)

                        Compare Q1–Q3 regional revenue trends across West/East/Central, generate a bar chart, and export a 4-page executive PDF report.
                        """,
                        """
                        📎 添付ファイル（ローカルにアップロード済み）：
                        - [sales_q3.csv](file:///Users/demo/Documents/sales_q3.csv) (512 B)
                        - [meeting_notes.md](file:///Users/demo/Documents/meeting_notes.md) (1.1 KB)

                        この 2 つのデータをもとに Q1〜Q3 の関東・関西・中部エリア別売上推移を比較し、棒グラフ付きの経営陣向け 4 ページ PDF レポートを作成して。
                        """,
                        """
                        📎 Ekler (yerel olarak yüklendi):
                        - [sales_q3.csv](file:///Users/demo/Documents/sales_q3.csv) (512 B)
                        - [meeting_notes.md](file:///Users/demo/Documents/meeting_notes.md) (1.1 KB)

                        Bu iki ham veriye dayanarak Q1–Q3 Marmara/Ege/Anadolu bölgesel gelir trendlerini karşılaştır, bir çubuk grafik oluştur ve yönetim sunumuna hazır 4 sayfalık PDF raporu dışa aktar.
                        """
                    ),
                    timestamp: isoAgo(minutes: 62)
                ),
                Self.toolMsg(
                    id: "c04-t1",
                    step: 1,
                    tools: ["read_file", "run_command", "write_file"],
                    thinking: Self.t("读取两份附件原始数据，汇总三季度区域环比与客单价，调用 Python 脚本渲染趋势图并合成 4 页 PDF 报告。", "讀取兩份附件原始資料，彙整第三季區域季增表現與客單價，呼叫 Python 腳本繪製趨勢圖並合成 4 頁 PDF 報告。", "Parsing attached CSV and review notes, computing QoQ regional deltas, plotting the bar chart, and exporting a 4-page PDF.", "添付 CSV と議事録を読み込み、エリア別四半期推移を集計して棒グラフと 4 ページ PDF を生成します。", "Ekli CSV ve toplantı notları ayrıştırılıyor, çeyreklik bölgesel değişimler hesaplanıyor, çubuk grafik çiziliyor ve 4 sayfalık PDF dışa aktarılıyor."),
                    thinkingDuration: "5.1s",
                    toolDetails: [
                        ["name": "read_file", "summary": "Documents/sales_q3.csv & meeting_notes.md", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "run_command", "summary": "python3 scripts/build_q3_report.py --chart --pdf", "status": "done", "duration": "2.4s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c04-a2",
                    step: 2,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t(
                        """
                        已完成 Q1–Q3 销售归因分析并打包了 **4 页高管汇报 PDF**（点击下方文件名或图表即可全屏预览与分享导出）：

                        | 区域 | Q1 (万) | Q2 (万) | Q3 (万) | 环比增速 |
                        | --- | ---: | ---: | ---: | ---: |
                        | 华东区 | 240 | 288 | 356 | **+23.6%** |
                        | 华南区 | 195 | 224 | 271 | +21.0% |
                        | 华北区 | 162 | 175 | 209 | +19.4% |

                        ![Q1-Q3 分区销售增长趋势图](file:///Users/demo/Documents/sales_chart.png)

                        ### 生成产物与原始文档
                        - 📄 [三季度销售报告.pdf](file:///Users/demo/Documents/三季度销售报告.pdf)（共 4 页：封面概览 / 核心趋势图表 / 区域拆解 / Q4 行动建议）
                        - 📊 [sales_chart.png](file:///Users/demo/Documents/sales_chart.png)
                        - 📑 [销售数据.csv](file:///Users/demo/Documents/销售数据.csv) · [会议纪要.md](file:///Users/demo/Documents/会议纪要.md)
                        """,
                        """
                        已完成 Q1–Q3 銷售歸因分析並打包 **4 頁高階主管簡報 PDF**（點擊下方檔名或圖表即可全螢幕預覽與分享匯出）：

                        | 區域 | Q1 (萬) | Q2 (萬) | Q3 (萬) | 季增率 |
                        | --- | ---: | ---: | ---: | ---: |
                        | 北部區 | 240 | 288 | 356 | **+23.6%** |
                        | 中部區 | 195 | 224 | 271 | +21.0% |
                        | 南部區 | 162 | 175 | 209 | +19.4% |

                        ![Q1-Q3 分區銷售成長趨勢圖](file:///Users/demo/Documents/sales_chart.png)

                        ### 輸出成品與原始檔案
                        - 📄 [第三季銷售報告.pdf](file:///Users/demo/Documents/第三季銷售報告.pdf)（共 4 頁：封面概覽 / 核心趨勢圖表 / 區域拆解 / Q4 行動建議）
                        - 📊 [sales_chart.png](file:///Users/demo/Documents/sales_chart.png)
                        - 📑 [銷售資料.csv](file:///Users/demo/Documents/銷售資料.csv) · [會議紀錄.md](file:///Users/demo/Documents/會議紀錄.md)
                        """,
                        """
                        Completed Q1–Q3 revenue attribution and packaged a **4-page executive PDF report** (tap any file or chart below for full-screen Quick Look):

                        | Region | Q1 ($K) | Q2 ($K) | Q3 ($K) | QoQ Growth |
                        | --- | ---: | ---: | ---: | ---: |
                        | West Coast | 240 | 288 | 356 | **+23.6%** |
                        | East Coast | 195 | 224 | 271 | +21.0% |
                        | Central | 162 | 175 | 209 | +19.4% |

                        ![Q1-Q3 Regional Sales Trend](file:///Users/demo/Documents/sales_chart.png)

                        ### Deliverables & Source Files
                        - 📄 [q3_sales_report.pdf](file:///Users/demo/Documents/q3_sales_report.pdf) (4 pages: Cover, Charts, Regional Breakdown, Q4 Plan)
                        - 📊 [sales_chart.png](file:///Users/demo/Documents/sales_chart.png)
                        - 📑 [sales_q3.csv](file:///Users/demo/Documents/sales_q3.csv) · [meeting_notes.md](file:///Users/demo/Documents/meeting_notes.md)
                        """,
                        """
                        Q1〜Q3 の売上要因分析を完了し、**経営陣向け 4 ページ PDF レポート**を生成しました（ファイル名やグラフをタップするとフルスクリーン表示・共有できます）：

                        | エリア | Q1 (百万円) | Q2 (百万円) | Q3 (百万円) | 前四半期比 |
                        | --- | ---: | ---: | ---: | ---: |
                        | 関東エリア | 240 | 288 | 356 | **+23.6%** |
                        | 関西エリア | 195 | 224 | 271 | +21.0% |
                        | 中部エリア | 162 | 175 | 209 | +19.4% |

                        ![Q1-Q3 エリア別売上推移グラフ](file:///Users/demo/Documents/sales_chart.png)

                        ### 成果物と元データ
                        - 📄 [q3_sales_report.pdf](file:///Users/demo/Documents/q3_sales_report.pdf)（全 4 ページ：サマリー / 推移グラフ / エリア別詳細 / Q4 施策）
                        - 📊 [sales_chart.png](file:///Users/demo/Documents/sales_chart.png)
                        - 📑 [sales_q3.csv](file:///Users/demo/Documents/sales_q3.csv) · [meeting_notes.md](file:///Users/demo/Documents/meeting_notes.md)
                        """,
                        """
                        Q1–Q3 gelir analizi tamamlandı ve **4 sayfalık yönetici PDF raporu** paketlendi (tam ekran önizleme ve paylaşım için aşağıdaki dosya veya grafiğe dokunun):

                        | Bölge | Q1 ($K) | Q2 ($K) | Q3 ($K) | Çeyreklik Artış |
                        | --- | ---: | ---: | ---: | ---: |
                        | Marmara | 240 | 288 | 356 | **+%23,6** |
                        | Ege | 195 | 224 | 271 | +%21,0 |
                        | Anadolu | 162 | 175 | 209 | +%19,4 |

                        ![Q1-Q3 Bölgesel Gelir Trendi](file:///Users/demo/Documents/sales_chart.png)

                        ### Üretilen Çıktılar ve Kaynak Dosyalar
                        - 📄 [q3_sales_report.pdf](file:///Users/demo/Documents/q3_sales_report.pdf) (4 sayfa: Özet Kapak, Trend Grafiği, Bölgesel Kırılım, Q4 Eylem Planı)
                        - 📊 [sales_chart.png](file:///Users/demo/Documents/sales_chart.png)
                        - 📑 [sales_q3.csv](file:///Users/demo/Documents/sales_q3.csv) · [meeting_notes.md](file:///Users/demo/Documents/meeting_notes.md)
                        """
                    ),
                    artifacts: [
                        [
                            "uri": Self.t("file:///Users/demo/Documents/三季度销售报告.pdf", "file:///Users/demo/Documents/第三季銷售報告.pdf", "file:///Users/demo/Documents/q3_sales_report.pdf", "file:///Users/demo/Documents/q3_sales_report.pdf", "file:///Users/demo/Documents/q3_sales_report.pdf"),
                            "title": Self.t("三季度销售报告.pdf", "第三季銷售報告.pdf", "q3_sales_report.pdf", "q3_sales_report.pdf", "q3_sales_report.pdf"),
                            "summary": Self.t("2026 Q1-Q3 区域经营分析与 Q4 资源排期报告（4 页 PDF）", "2026 Q1-Q3 區域營運分析與 Q4 資源排程報告（4 頁 PDF）", "2026 Q1–Q3 regional sales analysis and Q4 action plan (4-page PDF)", "2026 Q1〜Q3 エリア別売上分析および Q4 アクション計画（4 ページ PDF）", "2026 Q1–Q3 bölgesel satış analizi ve Q4 eylem planı (4 sayfa PDF)"),
                            "userFacing": true
                        ]
                    ],
                    timestamp: isoAgo(minutes: 58)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 58),
            unread: true,
            pinned: false,
            modelId: "gemini-4-neon-high",
            modelName: "Gemini 4 Neon (High)",
            startedAt: isoAgo(minutes: 62),
            contextMeter: Self.meter(used: 126_800, maxTokens: 512_000, tps: 138.2, ttft: 4.4),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 9. Authentic Antigravity Implementation Plan + Mermaid + Proceed Approval Card (Multigravity)
        let c05Redesign = Conversation(
            id: "demo-0005-redesign",
            title: Self.t("边缘网关缓存与 SSR 架构重构", "邊緣閘道快取與 SSR 架構重構", "Edge SSR & canary caching plan", "Edge SSR・カナリアキャッシュ刷新計画", "Edge SSR ve canary önbellek mimari planı", vi: "Kế hoạch bộ nhớ đệm biên SSR & canary", ko: "엣지 SSR 및 카나리 캐싱 아키텍처", ptBR: "Plano de SSR de borda e cache canário", ru: "План Edge SSR и канареечного кэша", es: "Plan de Edge SSR y caché canario", de: "Edge-SSR- & Canary-Caching-Plan", fr: "Plan cache canari et SSR en périphérie", id: "Rencana cache canary & Edge SSR", th: "แผนปรับสถาปัตยกรรมแคช Edge SSR และ Canary", it: "Piano Edge SSR e caching canary", pl: "Plan cache Edge SSR i wdrożenia canary", ar: "خطة تخزين SSR المؤقت على الحافة", uk: "План крайового кешування SSR", he: "תוכנית מטמון קצה עבור SSR", ms: "Pelan Cache Pinggir SSR"),
            workspaceName: "Multigravity",
            workspaceUri: "file:///Users/demo/Projects/antigravity-mobile",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("14秒", "14秒", "14s", "14秒", "14 sn"),
            messages: [
                Self.userMsg(
                    id: "c05-u0",
                    step: 0,
                    text: Self.t("/plan 帮我先梳理官网边缘缓存与首页 SSR 改造方案，输出 `implementation_plan.md` 列出基线指标、灰度切流拓扑和回滚门禁，我审完点 Proceed 再动手。", "/plan 幫我先梳理官網邊緣快取與首頁 SSR 改造方案，輸出 `implementation_plan.md` 列出基線指標、金絲雀切流拓樸與回滾門檻，我審完點 Proceed 再動手。", "/plan Draft an `implementation_plan.md` for our Edge SSR & canary caching rollout with real LCP baselines, routing topology, and rollback gates before editing code.", "/plan コード変更の前に、公式サイトの Edge SSR とカナリアキャッシュ導入に向けた `implementation_plan.md`（実測ベースライン・切替構成・ロールバック条件）を作って。レビューして Proceed を押したら実装に入ろう。", "/plan Kod değişikliğine başlamadan önce Edge SSR ve canary önbellek geçişi için gerçek LCP baz değerlerini, yönlendirme topolojisini ve geri alma kapılarını içeren `implementation_plan.md` hazırla; inceleyip Devam Et'e basınca geçelim."),
                    timestamp: isoAgo(minutes: 18),
                    slashCommands: [["name": "plan", "description": Self.t("先拆解架构、关键路径与风险，确认后再动手改代码", "先拆解架構、關鍵路徑與風險，確認後再動手修改程式碼", "Plan carefully before executing a task", "実装前に構成・マイルストーン・リスクを整理して合意形成", "Koda dokunmadan önce mimariyi, kritik yolu ve riskleri planlar")]]
                ),
                Self.toolMsg(
                    id: "c05-t1",
                    step: 1,
                    tools: ["read_file", "grep_search", "write_file"],
                    thinking: Self.t("汇总近 7 天 Cloudflare Web Vitals 基线与当前静态打包产物体积，拆解 Edge Worker 灰度路由、ISR 60s 缓存与 5 秒自动回退方案写入 implementation_plan.md。", "彙整近 7 天 Cloudflare Web Vitals 基線與目前靜態打包檔案大小，拆解 Edge Worker 金絲雀路由、ISR 60s 快取與 5 秒自動回退方案寫入 implementation_plan.md。", "Analyzing 7-day Web Vitals baseline and bundle footprint; structuring Edge Worker canary routing, 60s ISR cache, and 5s auto-rollback inside implementation_plan.md.", "直近 7 日間の Web Vitals ベースラインとバンドル構成を分析し、Edge Worker カナリア配信・60秒 ISR・5秒自動ロールバックを `implementation_plan.md` にまとめます。", "Son 7 günlük Web Vitals baz değerleri ve paket boyutu analiz ediliyor; Edge Worker canary yönlendirmesi, 60 sn ISR önbelleği ve 5 sn otomatik geri alma planı implementation_plan.md içine yapılandırılıyor."),
                    thinkingDuration: "7.8s",
                    toolDetails: [
                        ["name": "read_file", "summary": "web/next.config.ts & worker/edge_router.ts", "status": "done", "duration": "0.3s", "stepIndex": 1],
                        ["name": "write_file", "summary": "brain/demo-0005/implementation_plan.md (RequestFeedback=true)", "status": "done", "duration": "0.4s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c05-a2",
                    step: 2,
                    model: "gemini-4-neon-xhigh",
                    modelName: "Gemini 4 Neon (XHigh)",
                    text: Self.t(
                        """
                        已完成基线审计并起草实施计划 [implementation_plan.md](file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md)，核心灰度切流拓扑如下：

                        ```mermaid
                        graph TD
                            U[访客流量] --> EDGE[Edge Worker]
                            EDGE -->|10% 灰度| NEW[Next.js 16 SSR]
                            EDGE -->|90% 基线| OLD[静态资源包]
                            NEW -->|LCP 达标| PROMOTE[全量 100%]
                        ```

                        | 指标 | 基线 P75 | 目标 |
                        | --- | ---: | ---: |
                        | 首页 LCP | `2.64 s` | **`1.20 s`** |
                        | 核心 JS | `184 KB` | **`95 KB`** |
                        | 异常回退 | `~8 min` | **`5 s`** |

                        请审阅上方计划文档，确认无误后点击下方 **Proceed** 启动分阶段编码与自动化验收。
                        """,
                        """
                        已完成基線稽核並起草執行計畫 [implementation_plan.md](file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md)，核心金絲雀切流拓樸如下：

                        ```mermaid
                        graph TD
                            U[訪客流量] --> EDGE[Edge Worker]
                            EDGE -->|10% 金絲雀| NEW[Next.js 16 SSR]
                            EDGE -->|90% 基線| OLD[靜態資源包]
                            NEW -->|LCP 達標| PROMOTE[全量 100%]
                        ```

                        | 指標 | 基線 P75 | 目標 |
                        | --- | ---: | ---: |
                        | 首頁 LCP | `2.64 s` | **`1.20 s`** |
                        | 核心 JS | `184 KB` | **`95 KB`** |
                        | 異常回退 | `~8 min` | **`5 s`** |

                        請審閱上方計畫文件，確認無誤後點擊下方 **Proceed** 啟動分階段開發與自動化驗收。
                        """,
                        """
                        Baseline audit complete and implementation plan drafted in [implementation_plan.md](file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md). Core canary routing pipeline:

                        ```mermaid
                        graph TD
                            U[Visitor Traffic] --> EDGE[Edge Worker]
                            EDGE -->|10% Canary| NEW[Next.js 16 SSR]
                            EDGE -->|90% Baseline| OLD[Static Bundle]
                            NEW -->|LCP Pass| PROMOTE[Promote 100%]
                        ```

                        | Metric | P75 Now | Target |
                        | --- | ---: | ---: |
                        | Home LCP | `2.64 s` | **`1.20 s`** |
                        | Crit. JS | `184 KB` | **`95 KB`** |
                        | Rollback | `~8 min` | **`5 s`** |

                        Review the artifact above and tap **Proceed** below to begin phased implementation.
                        """,
                        """
                        ベースライン調査を完了し、実装計画書 [implementation_plan.md](file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md) を作成しました。カナリア切替フローは以下のとおりです：

                        ```mermaid
                        graph TD
                            U[アクセス流入] --> EDGE[Edge Worker]
                            EDGE -->|10% カナリア| NEW[Next.js 16 SSR]
                            EDGE -->|90% 現行| OLD[静的バンドル]
                            NEW -->|LCP 合格| PROMOTE[全量 100%]
                        ```

                        | 指標 | 現行 P75 | 目標 |
                        | --- | ---: | ---: |
                        | LCP | `2.64 s` | **`1.20 s`** |
                        | 初期 JS | `184 KB` | **`95 KB`** |
                        | 切り戻し | `約8分` | **`5 s`** |

                        計画書をご確認のうえ、問題なければ下の **Proceed** をタップして段階的実装を開始してください。
                        """,
                        """
                        Baz değer denetimi tamamlandı ve uygulama planı [implementation_plan.md](file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md) dosyasına yazıldı. Temel canary yönlendirme akışı:

                        ```mermaid
                        graph TD
                            U[Ziyaretçi Trafiği] --> EDGE[Edge Worker]
                            EDGE -->|%10 Canary| NEW[Next.js 16 SSR]
                            EDGE -->|%90 Mevcut| OLD[Statik Paket]
                            NEW -->|LCP Geçti| PROMOTE[Tam Geçiş %100]
                        ```

                        | Metrik | Mevcut P75 | Hedef |
                        | --- | ---: | ---: |
                        | Ana Sayfa LCP | `2.64 s` | **`1.20 s`** |
                        | Kritik JS | `184 KB` | **`95 KB`** |
                        | Geri Alma | `~8 dk` | **`5 s`** |

                        Yukarıdaki plan çıktısını inceleyin ve aşamalı uygulamayı başlatmak için aşağıdaki **Devam Et** düğmesine dokunun.
                        """
                    ),
                    artifacts: [
                        [
                            "uri": "file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md",
                            "title": Self.t("Implementation Plan", "Implementation Plan", "Implementation Plan", "Implementation Plan", "Uygulama Planı"),
                            "summary": Self.t("官网 Edge Worker 10%→100% 灰度切流、Next.js 16 流式 SSR + 60s ISR 缓存与 5 秒自动熔断回滚实施方案（含验证计划）。", "官網 Edge Worker 10%→100% 金絲雀切流、Next.js 16 串流 SSR + 60s ISR 快取與 5 秒自動熔斷回滾執行方案（含驗證計畫）。", "Phased Edge Worker 10%→100% canary rollout, Next.js 16 streaming SSR + 60s ISR cache, and 5s automated rollback plan.", "Edge Worker 10%→100% カナリア配信・Next.js 16 ストリーミング SSR + 60秒 ISR キャッシュ・5秒自動ロールバック実装計画。", "Aşamalı Edge Worker %10→%100 canary dağıtımı, Next.js 16 akışlı SSR + 60 sn ISR önbelleği ve 5 sn otomatik geri alma planı."),
                            "requestFeedback": true,
                            "userFacing": true
                        ]
                    ],
                    timestamp: isoAgo(minutes: 14)
                )
            ],
            pendingInteraction: nil,
            canProceed: true,
            proceedArtifactUri: "file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md",
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 14),
            unread: true,
            pinned: false,
            modelId: "gemini-4-neon-xhigh",
            modelName: "Gemini 4 Neon (XHigh)",
            startedAt: isoAgo(minutes: 18),
            contextMeter: Self.meter(used: 156_200, maxTokens: 512_000, tps: 131.4, ttft: 7.2),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 10. Receipt OCR with 2 Image Previews & Reconciliation Table
        let c06Invoice = Conversation(
            id: "demo-0006-invoice",
            title: Self.t("差旅发票 OCR 识别与报销汇总", "差旅發票 OCR 辨識與報帳彙整", "Travel receipt OCR & reconciliation", "出張領収書のOCR読取と経費精算", "Seyahat fişi OCR tarama ve masraf mutabakatı", vi: "Quét OCR hóa đơn công tác & quyết toán", ko: "출장 영수증 OCR 인식 및 경비 정산", ptBR: "OCR de recibos de viagem e reembolso", ru: "OCR чеков командировок и сверка", es: "OCR de recibos de viaje y conciliación", de: "Reisebeleg-OCR & Abrechnung", fr: "OCR des reçus de voyage et rapprochement", id: "OCR struk perjalanan & rekonsiliasi", th: "OCR ใบเสร็จเดินทางและสรุปเบิกจ่าย", it: "OCR ricevute di viaggio e riconciliazione", pl: "OCR paragonów z delegacji i rozliczenie", ar: "التعرّف الضوئي على فواتير السفر ومطابقتها", uk: "OCR і звірка рахунків за відрядження", he: "זיהוי OCR והתאמת חשבוניות נסיעה", ms: "OCR & Penyelarasan Invois Perjalanan"),
            workspaceName: Self.t("数据分析台", "資料分析中心", "Analytics Hub", "データ分析ハブ", "Veri Analiz Merkezi", vi: "Trung tâm Phân tích", ko: "데이터 분석 허브", ptBR: "Central de Análise", ru: "Центр аналитики", es: "Centro de Análisis", de: "Analyse-Hub", fr: "Centre analytique", id: "Pusat Analitik", th: "ศูนย์วิเคราะห์ข้อมูล", it: "Hub analitico", pl: "Centrum analityczne", ar: "مركز التحليلات", uk: "Центр аналітики", he: "מרכז אנליטיקה", ms: "Hab Analitik"),
            workspaceUri: "file:///Users/demo/Projects/data-analytics",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("9秒", "9秒", "9s", "9秒", "9 sn"),
            messages: [
                Self.userMsg(
                    id: "c06-u0",
                    step: 0,
                    text: Self.t("帮我识别这两张出差报销发票图片，提取开票商户、发票号和含税金额，做成报销对账表。", "幫我辨識這兩張出差報帳發票圖片，擷取開立商戶、發票號碼與含稅金額，整理成報帳對帳表。", "Extract merchants, receipt numbers, and totals from these two travel receipts into a clean expense table.", "この 2 枚の出張領収書を OCR 読み取りして、店舗名・伝票番号・税込金額を経費精算テーブルにまとめて。", "Bu iki seyahat fişi görselinden satıcı adlarını, fiş numaralarını ve KDV dahil toplam tutarları çıkarıp düzenli bir masraf tablosu hazırla."),
                    imageUrls: [
                        "file:///Users/demo/Documents/invoice_coffee.jpg",
                        "file:///Users/demo/Documents/invoice_taxi.jpg"
                    ],
                    timestamp: isoAgo(minutes: 95)
                ),
                Self.toolMsg(
                    id: "c06-t1",
                    step: 1,
                    tools: ["read_file", "call_mcp_tool"],
                    thinking: Self.t("调用本地 OCR 解析两张票据图片并核验票号、日期与价税合计字段。", "呼叫本機 OCR 解析兩張票據圖片並核驗發票號碼、日期與含稅總計欄位。", "Running OCR extraction across both receipt photos and validating totals.", "2 枚の領収書画像を OCR 解析し、伝票番号と税込合計を突合します。", "Her iki fiş fotoğrafı üzerinde yerel OCR çıkarımı çalıştırılıyor ve fiş numaralarıyla toplam tutarlar doğrulanıyor."),
                    thinkingDuration: "3.1s",
                    toolDetails: [
                        ["name": "read_file", "summary": "invoice_coffee.jpg & invoice_taxi.jpg", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "call_mcp_tool", "summary": "xiaomi_ocr: ocr_document (2 images)", "status": "done", "duration": "1.8s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c06-a2",
                    step: 2,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t(
                        """
                        已完成 **2 张报销发票** OCR 提取与验真（点上方图片可双指缩放查看原票细节）：

                        | 序号 | 报销类别 | 开票商户 / 行程 | 发票号码 | 含税金额 | 验真状态 |
                        | :---: | --- | --- | --- | ---: | :---: |
                        | 1 | 业务招待 / 餐饮 | 星河精品咖啡（北京国贸店） | `NO.20261108-88412` | **¥158.00** | ✅ 已验真 |
                        | 2 | 市内交通 / 出租 | 京B·82716 首都机场 → 国贸CBD | `NO.20261108-51904` | **¥116.00** | ✅ 已验真 |

                        **合计报销金额：¥274.00**。如需导出报销汇总 CSV，直接回复即可。
                        """,
                        """
                        已完成 **2 張報帳發票** OCR 擷取與驗證（點按上方圖片可雙指縮放檢視原票細節）：

                        | 序號 | 報帳類別 | 開立商戶 / 行程 | 發票號碼 | 含稅金額 | 驗證狀態 |
                        | :---: | --- | --- | --- | ---: | :---: |
                        | 1 | 業務交際 / 餐飲 | 星河精品咖啡（台北信義店） | `NO.20261108-88412` | **NT$750** | ✅ 已驗證 |
                        | 2 | 交通費 / 計程車 | TDE-8271 桃園機場 → 信義區 | `NO.20261108-51904` | **NT$1,350** | ✅ 已驗證 |

                        **合計報帳金額：NT$2,100**。如需匯出報帳彙整 CSV，直接回覆即可。
                        """,
                        """
                        Extracted & verified **2 travel receipts** (tap images above to zoom in):

                        | # | Category | Merchant / Route | Receipt No. | Total | Status |
                        | :---: | --- | --- | --- | ---: | :---: |
                        | 1 | Team Coffee | Starburst Specialty Coffee · Downtown | `NO.20261108-88412` | **$23.00** | ✅ Verified |
                        | 2 | Airport Transit | Cab #82716 · SFO Terminal 2 → SoMa | `NO.20261108-51904` | **$51.00** | ✅ Verified |

                        **Reimbursable Total: $74.00**. Reply "Export CSV" to package for finance.
                        """,
                        """
                        **2 枚の領収書** の OCR 抽出と検証が完了しました（上の画像をタップして拡大確認できます）：

                        | # | 費目 | 店舗 / 乗車区間 | 伝票番号 | 税込金額 | 状態 |
                        | :---: | --- | --- | --- | ---: | :---: |
                        | 1 | 会議費 / カフェ | スターバースト珈琲 渋谷スクランブル店 | `NO.20261108-88412` | **¥2,850** | ✅ 確認済み |
                        | 2 | 旅費交通費 | 品川 500 あ 8271 · 羽田空港T2 → 渋谷 | `NO.20261108-51904` | **¥9,000** | ✅ 確認済み |

                        **精算合計：¥11,850**。経理提出用の CSV 出力が必要ならそのまま返信してください。
                        """,
                        """
                        **2 seyahat fişi** OCR ile çıkarıldı ve doğrulandı (yakınlaştırmak için yukarıdaki görsellere dokunun):

                        | # | Kategori | Satıcı / Güzergah | Fiş No | Tutar | Durum |
                        | :---: | --- | --- | --- | ---: | :---: |
                        | 1 | Ekip Kahvesi | Starburst Nitelikli Kahve · Kadıköy | `NO.20261108-88412` | **800 ₺** | ✅ Doğrulandı |
                        | 2 | Havalimanı Ulaşımı | 34 TDE 827 · İGA → Levent | `NO.20261108-51904` | **1.450 ₺** | ✅ Doğrulandı |

                        **Toplam Masraf Tutarı: 2.250 ₺**. Muhasebe için CSV dışa aktarımı isterseniz doğrudan yanıtlayabilirsiniz.
                        """
                    ),
                    timestamp: isoAgo(minutes: 92)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 92),
            unread: false,
            pinned: false,
            modelId: "gemini-4-neon-high",
            modelName: "Gemini 4 Neon (High)",
            startedAt: isoAgo(minutes: 95),
            contextMeter: Self.meter(used: 78_200, maxTokens: 512_000, tps: 140.4, ttft: 3.9),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 11. Pending Workflow Approval Interaction (4-button Workflow Gate)
        let c13WorkflowApproval = Conversation(
            id: "demo-0013-wf-approval",
            title: Self.t("发布前自动化回归与灰度审批", "發布前自動化迴歸與金絲雀審批", "Pre-release canary pipeline approval", "リリース前カナリア検証ワークフロー承認", "Sürüm öncesi canary hattı çalıştırma onayı", vi: "Phê duyệt pipeline canary trước phát hành", ko: "출시 전 카나리 파이프라인 실행 승인", ptBR: "Aprovação do pipeline canário pré-release", ru: "Одобрение канареечного пайплайна", es: "Aprobación del pipeline canario", de: "Freigabe Canary-Pipeline vor Release", fr: "Validation du pipeline canari pré-version", id: "Persetujuan pipeline canary pra-rilis", th: "อนุมัติไปป์ไลน์ Canary ก่อนปล่อยเวอร์ชัน", it: "Approvazione pipeline canary pre-rilascio", pl: "Zatwierdzenie potoku canary przed wydaniem", ar: "الموافقة على خط Canary قبل الإصدار", uk: "Схвалення пайплайна Canary перед релізом", he: "אישור צינור Canary לפני שחרור", ms: "Kelulusan Talian Canary Prapelancaran"),
            workspaceName: Self.t("部署脚本", "部署腳本", "Deploy Scripts", "デプロイ管理", "Dağıtım Betikleri", vi: "Kịch bản Triển khai", ko: "배포 스크립트", ptBR: "Scripts de Deploy", ru: "Скрипты деплоя", es: "Scripts de despliegue", de: "Deploy-Skripte", fr: "Scripts de déploiement", id: "Skrip Deploy", th: "สคริปต์ดีพลอย", it: "Script di deploy", pl: "Skrypty wdrożenia", ar: "سكربتات النشر", uk: "Скрипти розгортання", he: "סקריפטי פריסה", ms: "Skrip Kerahan"),
            workspaceUri: "file:///Users/demo/Projects/deploy-scripts",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("等待审批", "等待審批", "Awaiting Approval", "承認待ち", "Onay Bekliyor"),
            messages: [
                Self.userMsg(
                    id: "c13-u0",
                    step: 0,
                    text: Self.t("跑一下 `canary_rollout.py` 灰度发布流水线：先扫描过期 Redis 会话键，再切 10% 流量并做冒烟验证，正式执行前向我申请审批。", "跑一下 `canary_rollout.py` 金絲雀發布管線：先掃描過期 Redis 工作階段鍵，再切 10% 流量並做冒煙驗證，正式執行前向我申請審批。", "Run `canary_rollout.py` to scan expired Redis session keys, shift 10% canary traffic, and execute smoke probes — ask for approval before running.", "`canary_rollout.py` のカナリア配信パイプラインを回したい。期限切れ Redis キー確認・10% 切替・スモーク検証の前に実行承認リクエストを送って。", "Süresi dolmuş Redis oturum anahtarlarını taramak, %10 canary trafiği yönlendirmek ve duman testlerini çalıştırmak için `canary_rollout.py` hattını başlat — çalıştırmadan önce benden onay iste."),
                    timestamp: isoAgo(minutes: 8)
                ),
                Self.toolMsg(
                    id: "c13-t1",
                    step: 1,
                    tools: ["read_file", "run_command"],
                    thinking: Self.t("读取 deploy/canary_rollout.py 验证并发上限与只读 preflight，并封装为 run_workflow 审批请求等待用户放行。", "讀取 deploy/canary_rollout.py 驗證並行上限與唯讀 preflight，並封裝為 run_workflow 審批請求等待使用者核准。", "Inspecting deploy/canary_rollout.py concurrency bounds and staging dry-run output before requesting run_workflow approval.", "`deploy/canary_rollout.py` の並列制限とドライラン結果を確認し、`run_workflow` の実行承認を申請します。", "run_workflow onayı istemeden önce deploy/canary_rollout.py eşzamanlılık sınırları ve salt okunur ön kontrol çıktısı doğrulanıyor."),
                    thinkingDuration: "4.5s",
                    toolDetails: [
                        ["name": "read_file", "summary": "deploy/canary_rollout.py (L1-L46)", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "run_command", "summary": "redis-cli --scan --pattern 'v1:session:tmp:*' | wc -l", "status": "done", "duration": "1.1s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c13-a2",
                    step: 2,
                    model: "claude-opus-5-5-high",
                    modelName: "Claude Opus 5.5 (High)",
                    text: Self.t("预检查完成：命中 `v1:session:tmp:*` 过期键 14,200 条，随后将执行 10% 灰度放量与 18 项冒烟断言。请在下方审批卡片中确认是否运行该工作流。", "預先檢查完成：命中 `v1:session:tmp:*` 過期鍵 14,200 筆，接著將執行 10% 金絲雀切流與 18 項冒煙斷言。請在下方審批卡片中確認是否執行該工作流程。", "Preflight complete: 14,200 expired `v1:session:tmp:*` keys matched, followed by 10% canary shift and 18 smoke checks. Approve or deny the workflow below.", "事前チェック完了：`v1:session:tmp:*` 配下の期限切れキー 14,200 件を確認後、10% カナリア配信と 18 項目のスモーク検証を実行します。下の承認カードから許可または拒否を選択してください。", "Ön kontrol tamamlandı: süresi dolmuş 14.200 `v1:session:tmp:*` anahtarı eşleşti; ardından %10 canary geçişi ve 18 duman testi çalıştırılacak. Aşağıdaki onay kartından iş akışını onaylayın veya reddedin."),
                    timestamp: isoAgo(minutes: 6)
                )
            ],
            pendingInteraction: [
                "type": "workflow_approval",
                "trajectoryId": "demo-0013-wf-approval",
                "stepIndex": 2,
                "title": Self.t("高危环境变更 · 请求执行工作流", "高風險環境變更 · 請求執行工作流程", "Production Change · Workflow Approval", "本番環境変更 · ワークフロー実行承認", "Üretim Değişikliği · İş Akışı Onayı"),
                "description": Self.t("将清理过期会话缓存前缀、切 10% 灰度流量并触发网关热重载。", "將清理過期工作階段快取前綴、切換 10% 金絲雀流量並觸發閘道熱重載。", "Cleans expired Redis session prefixes, shifts 10% canary traffic, and hot-reloads gateway.", "期限切れ Redis キャッシュを削除し、10% カナリア配信と本番ゲートウェイのホットリロードを実行します。", "Süresi dolmuş Redis oturum öneklerini temizler, %10 canary trafiği yönlendirir ve gateway'i kesintisiz yeniden yükler."),
                "commandLine": "python3 deploy/canary_rollout.py --traffic 10% --reload-gateway",
                "workflowApproval": [
                    "description": Self.t("生产网关灰度放量与缓存清理 · 预计影响 14,200 个过期键，活跃 SSE 连接零中断。", "正式閘道金絲雀導流與快取清理 · 預計影響 14,200 個過期鍵，活躍 SSE 連線零中斷。", "Canary Rollout & Cache Cleanup · Affects 14,200 expired TTL keys; active SSE streams stay connected.", "本番カナリア配信＆キャッシュ掃除 · 対象 14,200 キー、稼働中 SSE 接続は維持されます。", "Canary Dağıtım ve Önbellek Temizliği · Süresi dolmuş 14.200 TTL anahtarını etkiler; aktif SSE akışları kesilmez."),
                    "scriptPath": "deploy/canary_rollout.py",
                    "script": """
                    #!/usr/bin/env python3
                    from workflow import phase, run_command

                    with phase("preflight"):
                        run_command("redis-cli --scan --pattern 'v1:session:tmp:*' | wc -l")
                    with phase("canary_and_reload"):
                        run_command("bash scripts/prod_cleanup.sh --prefix 'v1:session:tmp:*' --reload-gateway")
                    """,
                    "estimatedPhases": [
                        Self.t("Preflight 扫描 (14,200 keys)", "Preflight 掃描 (14,200 keys)", "Preflight Scan (14,200 keys)", "事前スキャン (14,200 keys)", "Ön Tarama (14.200 anahtar)"),
                        Self.t("清理缓存并灰度切流", "清理快取並金絲雀切流", "Clean Cache & Canary Shift", "掃除＆カナリア切替", "Önbellek Temizliği ve Canary Geçişi")
                    ],
                    "maxConcurrency": 2
                ],
                "options": [
                    ["id": "1", "text": Self.t("允许本次执行", "允許本次執行", "Allow Once", "今回のみ許可", "Bir Kez İzin Ver")],
                    ["id": "2", "text": Self.t("始终信任本工作流", "一律信任此工作流程", "Always Trust Workflow", "このワークフローを常に許可", "Bu İş Akışına Her Zaman Güven")],
                    ["id": "5", "text": Self.t("拒绝并中止", "拒絕並中止", "Deny & Abort", "実行を拒否", "Reddet ve Durdur"), "isDeny": true]
                ]
            ],
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 6),
            unread: false,
            pinned: false,
            modelId: "claude-opus-5-5-high",
            modelName: "Claude Opus 5.5 (High)",
            startedAt: isoAgo(minutes: 8),
            contextMeter: Self.meter(used: 54_800, maxTokens: 200_000, tps: 71.2, ttft: 3.6),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 12. Running Background Tasks + Daemon Logs + Native Desktop-Parity Step Plan & Live Focus Timer
        let c14PlanItems: [[String: Any]] = [
            ["key": "hmr", "title": Self.t("启动 Vite 5173 热更新守护进程", "啟動 Vite 5173 熱重載常駐程式", "Start Vite 5173 HMR dev daemon", "Vite 5173 HMR 常駐サーバーを起動", "Vite 5173 HMR geliştirme servisini başlat"), "status": "done"],
            ["key": "bind", "title": Self.t("验证局域网绑定与端口健康探针", "驗證區域網路繫結與連接埠健康探針", "Verify LAN bind & port health probe", "LAN バインドとポート疎通を検証", "LAN bağlamasını ve port sağlık sondasını doğrula"), "status": "done"],
            ["key": "race", "title": Self.t("执行 Go -race 并发竞态回归测试", "執行 Go -race 並行競態迴歸測試", "Run Go -race concurrency test suite", "Go -race 並行レース回帰テストを実行", "Go -race eşzamanlılık regresyon testlerini çalıştır"), "status": "in_progress"],
            ["key": "report", "title": Self.t("汇总测试报告并推送移动端提醒", "彙整測試報告並推播行動端提醒", "Summarize results & send mobile alert", "検証結果を集計しモバイル通知を送信", "Sonuçları özetle ve mobil bildirim gönder"), "status": "pending"]
        ]
        let c14ActivePlan: [String: Any] = [
            "anchorStepIndex": 1,
            "items": c14PlanItems,
            "doneCount": 2,
            "totalCount": 4,
            "skippedCount": 0,
            "failedCount": 0
        ]
        let c14FocusText = Self.t(
            "正在运行 ./internal/cockpit/... Go 竞态回归测试",
            "正在執行 ./internal/cockpit/... Go 競態迴歸測試",
            "Running Go -race concurrency suite on ./internal/cockpit/...",
            "./internal/cockpit/... の Go -race 並行テストを実行中",
            "./internal/cockpit/... üzerinde Go -race eşzamanlılık paketi çalışıyor"
        )
        let c14Running = Conversation(
            id: "demo-0014-running",
            title: Self.t("本地 HMR 守护进程与竞态测试", "本機 HMR 常駐程式與競態測試", "Local HMR dev server & race suite", "ローカルHMR常駐サーバーとレース検証", "Yerel HMR geliştirme sunucusu ve yarış testi", vi: "Máy chủ HMR cục bộ & kiểm thử race", ko: "로컬 HMR 데몬 서버 및 race 테스트", ptBR: "Servidor HMR local e testes de race", ru: "Локальный HMR-сервер и race-тесты", es: "Servidor HMR local y pruebas de carrera", de: "Lokaler HMR-Server & Race-Tests", fr: "Serveur HMR local et suite de tests race", id: "Server HMR lokal & uji race condition", th: "เซิร์ฟเวอร์ HMR ในเครื่องและชุดทดสอบ race", it: "Server HMR locale e suite di test race", pl: "Lokalny serwer HMR i zestaw testów race", ar: "خادم HMR المحلي واختبارات التزامن", uk: "Локальний HMR-сервер і тести конкурентності", he: "שרת HMR מקומי ובדיקות מקביליות", ms: "Pelayan HMR Tempatan & Ujian Keserentakan"),
            workspaceName: Self.t("部署脚本", "部署腳本", "Deploy Scripts", "デプロイ管理", "Dağıtım Betikleri", vi: "Kịch bản Triển khai", ko: "배포 스크립트", ptBR: "Scripts de Deploy", ru: "Скрипты деплоя", es: "Scripts de despliegue", de: "Deploy-Skripte", fr: "Scripts de déploiement", id: "Skrip Deploy", th: "สคริปต์ดีพลอย", it: "Script di deploy", pl: "Skrypty wdrożenia", ar: "سكربتات النشر", uk: "Скрипти розгортання", he: "סקריפטי פריסה", ms: "Skrip Kerahan"),
            workspaceUri: "file:///Users/demo/Projects/deploy-scripts",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("运行中", "執行中", "Running", "実行中", "Çalışıyor"),
            messages: [
                Self.userMsg(
                    id: "c14-u0",
                    step: 0,
                    text: Self.t("把 Vite 热更新守护进程和 Go `-race` 并发回归测试同时跑起来，我在外面随时看步骤进度和实时日志，不需要的话直接手机停掉。", "把 Vite 熱重載常駐程式與 Go `-race` 並行迴歸測試同時啟動，我在外面隨時看步驟進度與即時日誌，不需要的話直接從手機停掉。", "Start the Vite HMR dev server daemon and the Go `-race` test suite so I can track step progress, tail logs, and stop tasks individually from mobile.", "Vite の HMR 常駐サーバーと Go の `-race` 並行回帰テストを同時に走らせて。外出先からステップ進捗とライブログ確認・個別停止ができるようにしたい。", "Vite HMR geliştirme sunucusu servisini ve Go `-race` test paketini birlikte başlat; dışarıdayken adım ilerlemesini, canlı günlükleri takip edip gerekirse telefondan tek tek durdurabileyim."),
                    timestamp: isoAgo(minutes: 4)
                ),
                Self.stepPlanMsg(
                    id: "c14-sp1",
                    step: 1,
                    items: c14PlanItems
                ),
                Self.toolMsg(
                    id: "c14-t2",
                    step: 2,
                    tools: ["run_command", "manage_task"],
                    thinking: Self.t("以 IsDaemon=true 拉起 Vite 5173 开发服务并确认端口就绪，现正持续监听 ./internal/cockpit/... 的 Go -race 并发测试输出。", "以 IsDaemon=true 啟動 Vite 5173 開發伺服器並確認連接埠就緒，目前持續監聽 ./internal/cockpit/... 的 Go -race 並行測試輸出。", "Started Vite HMR daemon on port 5173 and verified readiness; now streaming ./internal/cockpit/... Go -race test output.", "Vite HMR デーモンをポート 5173 で起動して疎通確認済み。現在 `./internal/cockpit/...` の Go -race テスト出力を監視中です。", "Vite HMR servisi 5173 portunda başlatıldı ve hazır olduğu doğrulandı; şimdi ./internal/cockpit/... Go -race test çıktısı canlı izleniyor."),
                    thinkingDuration: "2.3s",
                    toolDetails: [
                        ["name": "run_command", "summary": "npm run dev -- --host 0.0.0.0 --port 5173 (daemon)", "status": "done", "duration": "1.8s", "stepIndex": 1],
                        ["name": "run_command", "summary": "go test -race -count=1 ./internal/cockpit/...", "status": "running", "duration": "48s", "stepIndex": 2]
                    ],
                    focusText: c14FocusText,
                    startedAt: isoAgo(minutes: 0.8)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [
                [
                    "id": "task-vite-daemon",
                    "stepIndex": 1,
                    "commandLine": "npm run dev -- --host 0.0.0.0 --port 5173",
                    "toolName": "run_command",
                    "toolSummary": Self.t("Web 控制台 HMR 守护进程", "Web 控制台 HMR 常駐程式", "Web Console HMR Daemon", "Web コンソール HMR デーモン", "Web Konsol HMR Servisi"),
                    "toolAction": "running",
                    "startedAt": isoAgo(minutes: 6),
                    "isDaemon": true
                ],
                [
                    "id": "task-go-race",
                    "stepIndex": 2,
                    "commandLine": "go test -race -count=1 ./internal/cockpit/...",
                    "toolName": "run_command",
                    "toolSummary": Self.t("Go 并发竞态测试", "Go 並行競態測試", "Go Race-Detector Suite", "Go 並行レース検出テスト", "Go Yarış Dedektörü Paketi"),
                    "toolAction": "running",
                    "startedAt": isoAgo(minutes: 0.8),
                    "isDaemon": false
                ]
            ],
            queuedMessages: [],
            lastModified: ago(minutes: 2),
            unread: false,
            pinned: false,
            modelId: "gemini-4-hydrogen-high",
            modelName: "Gemini 4 Hydrogen (High)",
            startedAt: isoAgo(minutes: 4),
            contextMeter: Self.meter(used: 71_400, maxTokens: 512_000, tps: 168.0, ttft: 2.2),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: [],
            activeFocus: c14FocusText,
            activeFocusStartedAt: isoAgo(minutes: 0.8),
            activePlan: c14ActivePlan
        )

        // 13. Context Overflow + /compact rescue
        let c15Overflow = Conversation(
            id: "demo-0015-overflow",
            title: Self.t("反欺诈规则全量日志字段对比", "反詐欺規則全量日誌欄位對比", "Fraud rule schema drift audit", "不正検知ルール全量ログ差分監査", "Dolandırıcılık kuralları tam günlük şema denetimi", vi: "Kiểm tra lệch schema luật chống gian lận", ko: "이상거래 규칙 로그 스키마 변경 감사", ptBR: "Auditoria de schema de regras antifraude", ru: "Аудит дрейфа схем антифрода", es: "Auditoría de esquema de reglas antifraude", de: "Schema-Drift-Audit für Betrugsregeln", fr: "Audit de dérive de schéma antifraude", id: "Audit pergeseran skema aturan antifraud", th: "ตรวจความคลาดเคลื่อนสคีมากฎป้องกันทุจริต", it: "Audit drift schema regole antifrode", pl: "Audyt rozbieżności schematu reguł antyfraudowych", ar: "تدقيق انحراف مخطط قواعد مكافحة الاحتيال", uk: "Аудит розбіжностей схеми правил антифроду", he: "ביקורת סטיית סכימה בכללי מניעת הונאות", ms: "Audit Hanyutan Skema Peraturan Antifraud"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_ERROR",
            duration: Self.t("上下文已满", "上下文已滿", "Context Full", "コンテキスト満杯", "Bağlam Dolu"),
            messages: [
                Self.userMsg(
                    id: "c15-u0",
                    step: 0,
                    text: Self.t("把 `internal/rules/` 目录下 42 个反欺诈规则脚本和最近一周的压测 JSONL 全量读进来对比字段差异。", "把 `internal/rules/` 目錄下 42 個反詐欺規則腳本與最近一週的壓測 JSONL 全量讀進來比對欄位差異。", "Load all 42 fraud-rule scripts in `internal/rules/` alongside last week's load-test JSONL logs and compare schema drift.", "`internal/rules/` 配下の不正検知ルール 42 本と先週の負荷テスト JSONL ログを全量読み込んでスキーマ差分を比較して。", "`internal/rules/` altındaki 42 dolandırıcılık kuralı betiğini ve geçen haftaki yük testi JSONL günlüklerini tamamen yükleyip şema sapmalarını karşılaştır."),
                    timestamp: isoAgo(minutes: 130)
                ),
                Self.toolMsg(
                    id: "c15-t1",
                    step: 1,
                    tools: ["find_by_name", "read_file", "run_command"],
                    thinking: Self.t("批量读取 42 份规则文件与 7 天 JSONL 采样日志，当前上下文 token 接近窗口上限。", "批次讀取 42 份規則檔案與 7 天 JSONL 採樣日誌，目前上下文 token 接近視窗上限。", "Loading 42 rule files and 7-day JSONL benchmark dumps; context utilization approaching hard ceiling.", "42 本のルール定義と 7 日分の JSONL ログを読み込んだ結果、コンテキスト上限に近づいています。", "42 kural dosyası ve 7 günlük JSONL test dökümleri yükleniyor; bağlam kullanımı üst sınıra yaklaşıyor."),
                    thinkingDuration: "6.2s"
                ),
                Self.errorMsg(
                    id: "c15-e2",
                    step: 2,
                    text: Self.t("当前上下文已占用 **96.2% (192,400 / 200,000 tokens)**，触发 `context_overflow` 保护。建议发送 **`/compact`** 压缩早期工具调用日志，即可立刻释放约 70% 上下文继续分析。", "目前上下文已佔用 **96.2% (192,400 / 200,000 tokens)**，觸發 `context_overflow` 保護。建議傳送 **`/compact`** 壓縮早期工具呼叫日誌，即可立即釋放約 70% 上下文繼續分析。", "Context usage reached **96.2% (192,400 / 200,000 tokens)** (`context_overflow`). Send **`/compact`** below to compress verbose tool output and reclaim ~70% context immediately.", "コンテキスト使用率が **96.2%（192,400 / 200,000 tokens）** に達し `context_overflow` 保護が発動しました。下で **`/compact`** を送信すると冗長なツール出力を圧縮し、約 70% の枠を即座に解放して続行できます。", "Bağlam kullanımı **%96,2 (192.400 / 200.000 token)** seviyesine ulaştı ve `context_overflow` koruması devreye girdi. Ayrıntılı araç günlüklerini sıkıştırıp anında yaklaşık %70 bağlam açmak için aşağıdan **`/compact`** gönderin."),
                    attempts: 1,
                    max: 1,
                    errorKind: "context_overflow",
                    isOverflow: true
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 126),
            unread: false,
            pinned: false,
            modelId: "claude-opus-5-5-high",
            modelName: "Claude Opus 5.5 (High)",
            startedAt: isoAgo(minutes: 130),
            contextMeter: Self.meter(used: 192_400, maxTokens: 200_000, tps: 63.5, ttft: 4.8, isOverflow: true),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 14. Code Blocks (diff / SQL / bash) + Pre-populated Local Draft
        let c07Python = Conversation(
            id: "demo-0007-python",
            title: Self.t("交易流水特征管道向量化提速", "交易明細特徵管線向量化加速", "Vectorize 2M-row feature pipeline", "取引ログ200万件の特徴量パイプライン高速化", "2 milyon satırlık özellik hattını vektörleştir", vi: "Vector hóa pipeline 2M dòng giao dịch", ko: "200만 건 거래 피처 파이프라인 벡터화", ptBR: "Vetorizar pipeline de features (2M linhas)", ru: "Векторизация пайплайна на 2 млн строк", es: "Vectorizar pipeline de 2M filas", de: "Feature-Pipeline (2 Mio. Zeilen) vektorisieren", fr: "Vectoriser le pipeline (2 M de lignes)", id: "Vektorisasi pipeline fitur 2 juta baris", th: "เร่งความเร็วไปป์ไลน์ฟีเจอร์ 2 ล้านแถว", it: "Vettorizza pipeline feature (2M righe)", pl: "Wektoryzacja potoku cech (2 mln wierszy)", ar: "تسريع خط معالجة الميزات لمليوني صف", uk: "Прискорення конвеєра ознак на 2 млн рядків", he: "האצת צינור מאפיינים עבור 2M שורות", ms: "Pecutan Talian Ciri 2J Baris"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("11秒", "11秒", "11s", "11秒", "11 sn"),
            messages: [
                Self.userMsg(
                    id: "c07-u0",
                    step: 0,
                    text: Self.t("我们的特征清洗脚本跑 200 万条流水要 18 分钟，帮我用批量 SQL 聚合 + NumPy 向量化改写一下。", "我們的特徵清理腳本跑 200 萬筆交易明細要 18 分鐘，幫我用批次 SQL 聚合 + NumPy 向量化改寫一下。", "Our feature-prep script takes 18 minutes for 2M ledger rows. Rewrite it with set-based SQL + vectorized NumPy.", "200 万件の取引ログを処理する特徴量スクリプトが 18 分かかってます。SQL ウィンドウ集計＋NumPy ベクトル化で書き直して。", "Özellik hazırlama betiğimiz 2 milyon işlem satırı için 18 dakika sürüyor. Toplu pencere SQL'i ve vektörleştirilmiş NumPy ile yeniden yaz."),
                    timestamp: isoAgo(minutes: 165)
                ),
                Self.toolMsg(
                    id: "c07-t1",
                    step: 1,
                    tools: ["read_file", "run_command", "edit_file"],
                    thinking: Self.t("先跑 cProfile 确认 94% 耗时卡在逐行查库，改为单条窗口 SQL 下推加 NumPy 向量化衰减计算。", "先跑 cProfile 確認 94% 耗時卡在逐筆查詢資料庫，改為單一視窗 SQL 下推加上 NumPy 向量化衰減計算。", "Profiling confirms 94% wall time in row-by-row DB fetches; rewriting into window SQL + vectorized NumPy.", "cProfile で 94% が行単位 DB クエリと判明。ウィンドウ SQL 集約＋NumPy ベクトル化へ書き換えます。", "cProfile sürenin %94'ünün satır bazlı veritabanı sorgularında harcandığını doğruladı; pencere SQL'i ve vektörleştirilmiş NumPy yapısına geçiriliyor."),
                    thinkingDuration: "4.3s",
                    toolDetails: [
                        ["name": "read_file", "summary": "pipelines/feature_prep.py (L1-L148)", "status": "done", "duration": "0.1s", "stepIndex": 1],
                        ["name": "run_command", "summary": "pytest tests/test_feature_vectorized.py -v", "status": "done", "duration": "2.6s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c07-a2",
                    step: 2,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t(
                        """
                        已定位瓶颈在逐行 Python `for` 循环查库（200 万次往返），改造后端到端耗时由 **18 分钟降至 42 秒**：

                        ```sql
                        -- 1. 下推到数据库做窗口预聚合
                        SELECT user_id,
                               COUNT(*) FILTER (WHERE amount > 5000) AS high_amt_cnt,
                               AVG(amount) OVER (PARTITION BY user_id ORDER BY ts ROWS BETWEEN 20 PRECEDING AND CURRENT ROW) AS rolling_avg
                        FROM txn_ledger
                        WHERE ts >= NOW() - INTERVAL '30 days';
                        ```

                        ```diff
                        - for row in rows:
                        -     score += slow_python_decay(row.amount, row.days)
                        + scores = np.exp(-0.08 * days_arr) * np.log1p(amounts_arr)
                        ```

                        ```bash
                        pytest tests/test_feature_vectorized.py -v --benchmark-min-rounds=5
                        ```
                        """,
                        """
                        已定位瓶頸在於逐筆 Python `for` 迴圈查詢資料庫（200 萬次往返），改造後，端對端耗時由 **18 分鐘降至 42 秒**：

                        ```sql
                        -- 1. 下推至資料庫進行視窗預聚合
                        SELECT user_id,
                               COUNT(*) FILTER (WHERE amount > 5000) AS high_amt_cnt,
                               AVG(amount) OVER (PARTITION BY user_id ORDER BY ts ROWS BETWEEN 20 PRECEDING AND CURRENT ROW) AS rolling_avg
                        FROM txn_ledger
                        WHERE ts >= NOW() - INTERVAL '30 days';
                        ```

                        ```diff
                        - for row in rows:
                        -     score += slow_python_decay(row.amount, row.days)
                        + scores = np.exp(-0.08 * days_arr) * np.log1p(amounts_arr)
                        ```

                        ```bash
                        pytest tests/test_feature_vectorized.py -v --benchmark-min-rounds=5
                        ```
                        """,
                        """
                        Eliminated the row-by-row Python loop (2M DB round-trips), cutting runtime from **18m down to 42s**:

                        ```sql
                        -- 1. Push window aggregations into Postgres
                        SELECT user_id,
                               COUNT(*) FILTER (WHERE amount > 5000) AS high_amt_cnt,
                               AVG(amount) OVER (PARTITION BY user_id ORDER BY ts ROWS BETWEEN 20 PRECEDING AND CURRENT ROW) AS rolling_avg
                        FROM txn_ledger
                        WHERE ts >= NOW() - INTERVAL '30 days';
                        ```

                        ```diff
                        - for row in rows:
                        -     score += slow_python_decay(row.amount, row.days)
                        + scores = np.exp(-0.08 * days_arr) * np.log1p(amounts_arr)
                        ```

                        ```bash
                        pytest tests/test_feature_vectorized.py -v --benchmark-min-rounds=5
                        ```
                        """,
                        """
                        ボトルネックだった Python の 1 行ごとの DB 参照ループ（200 万往復）を解消し、処理時間を **18 分 → 42 秒** に短縮しました：

                        ```sql
                        -- 1. ウィンドウ集計を PostgreSQL 側へプッシュダウン
                        SELECT user_id,
                               COUNT(*) FILTER (WHERE amount > 5000) AS high_amt_cnt,
                               AVG(amount) OVER (PARTITION BY user_id ORDER BY ts ROWS BETWEEN 20 PRECEDING AND CURRENT ROW) AS rolling_avg
                        FROM txn_ledger
                        WHERE ts >= NOW() - INTERVAL '30 days';
                        ```

                        ```diff
                        - for row in rows:
                        -     score += slow_python_decay(row.amount, row.days)
                        + scores = np.exp(-0.08 * days_arr) * np.log1p(amounts_arr)
                        ```

                        ```bash
                        pytest tests/test_feature_vectorized.py -v --benchmark-min-rounds=5
                        ```
                        """,
                        """
                        Satır bazlı Python `for` döngüsü (2 milyon veritabanı gidiş-dönüşü) kaldırıldı; uçtan uca çalışma süresi **18 dakikadan 42 saniyeye** düştü:

                        ```sql
                        -- 1. Pencere toplamalarını PostgreSQL katmanına indir
                        SELECT user_id,
                               COUNT(*) FILTER (WHERE amount > 5000) AS high_amt_cnt,
                               AVG(amount) OVER (PARTITION BY user_id ORDER BY ts ROWS BETWEEN 20 PRECEDING AND CURRENT ROW) AS rolling_avg
                        FROM txn_ledger
                        WHERE ts >= NOW() - INTERVAL '30 days';
                        ```

                        ```diff
                        - for row in rows:
                        -     score += slow_python_decay(row.amount, row.days)
                        + scores = np.exp(-0.08 * days_arr) * np.log1p(amounts_arr)
                        ```

                        ```bash
                        pytest tests/test_feature_vectorized.py -v --benchmark-min-rounds=5
                        ```
                        """
                    ),
                    timestamp: isoAgo(minutes: 160)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 160),
            unread: false,
            pinned: false,
            modelId: "gemini-4-neon-high",
            modelName: "Gemini 4 Neon (High)",
            startedAt: isoAgo(minutes: 165),
            contextMeter: Self.meter(used: 114_200, maxTokens: 512_000, tps: 135.4, ttft: 4.1),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 15. Rich Rendering Showcase: Unread + Jupyter Notebook + LaTeX + Table (Pure Chat)
        let c16Notebook = Conversation(
            id: "demo-0016-notebook",
            title: Self.t("多资产凯利仓位推导与回测脚本", "多資產凱利倉位推導與回測腳本", "Multi-asset Kelly sizing & notebook", "マルチアセット・ケリー配分とノートブック", "Çoklu varlık Kelly pozisyon analizi ve notebook", vi: "Phân bổ Kelly đa tài sản & notebook", ko: "멀티에셋 켈리 비중 계산 및 노트북", ptBR: "Alocação Kelly multiativo e notebook", ru: "Критерий Келли по активам и ноутбук", es: "Tamaño Kelly multiactivo y notebook", de: "Multi-Asset-Kelly-Sizing & Notebook", fr: "Dimensionnement Kelly multi-actifs et notebook", id: "Alokasi Kelly multi-aset & notebook", th: "คำนวณสัดส่วน Kelly หลายสินทรัพย์และโน้ตบุ๊ก", it: "Dimensionamento Kelly multi-asset e notebook", pl: "Wieloaktywowy model Kelly'ego i notebook", ar: "تحجيم Kelly متعدد الأصول وNotebook", uk: "Мультиактивне масштабування Келлі та Notebook", he: "גודל פוזיציות Kelly רב-נכסי ו-Notebook", ms: "Pensaizan Kelly Berbilang Aset & Notebook"),
            workspaceName: "Chat",
            workspaceUri: "",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("12秒", "12秒", "12s", "12秒", "12 sn"),
            messages: [
                Self.userMsg(
                    id: "c16-u0",
                    step: 0,
                    text: Self.t("帮我推导一下带交易成本的凯利公式（Kelly Criterion）多资产扩展形式，并整理成一份可直接打开预览的 Jupyter Notebook。", "幫我推導一下含交易成本的凱利公式（Kelly Criterion）多資產擴展形式，並整理成一份可直接開啟預覽的 Jupyter Notebook。", "Derive the multi-asset Kelly Criterion with transaction costs and package it into a previewable Jupyter Notebook.", "取引コスト込みのマルチアセット版ケリー基準（Kelly Criterion）を導出して、そのままプレビューできる Jupyter Notebook にまとめて。", "İşlem maliyetlerini içeren çoklu varlık Kelly Kriteri (Kelly Criterion) formülünü türet ve doğrudan önizlenebilir bir Jupyter Notebook olarak paketle."),
                    timestamp: isoAgo(minutes: 210)
                ),
                Self.agentMsg(
                    id: "c16-a1",
                    step: 1,
                    model: "gemini-4-carbon-high",
                    modelName: "Gemini 4 Carbon (High)",
                    text: Self.t(
                        """
                        在存在滑点与单边手续费率 $c$ 时，单资产最优杠杆率 $f^*$ 满足期望对数收益最大化：

                        $$
                        f^* = \\frac{\\mu - r_f - c \\cdot \\tau}{\\sigma^2}
                        $$

                        拓展到相关性矩阵为 $\\Sigma$ 的多资产组合，向量解为：

                        $$
                        \\mathbf{f}^* = \\gamma \\cdot \\Sigma^{-1}(\\boldsymbol{\\mu} - r_f \\mathbf{1} - \\mathbf{c})
                        $$

                        | 参数档位 | 年化期望收益 | 最大回撤估计 | 建议系数 |
                        | --- | ---: | ---: | :---: |
                        | Full Kelly | 24.8% | -34.2% | $\\gamma = 1.0$ |
                        | Half Kelly（推荐） | 18.6% | -15.9% | $\\gamma = 0.5$ |
                        | Quarter Kelly | 11.2% | -7.4% | $\\gamma = 0.25$ |

                        完整分 Cell 回测脚本已写入：
                        📓 [analytics.ipynb](file:///Users/demo/Documents/analytics.ipynb)
                        """,
                        """
                        在存在滑價與單邊手續費率 $c$ 時，單資產最佳槓桿率 $f^*$ 滿足期望對數報酬最大化：

                        $$
                        f^* = \\frac{\\mu - r_f - c \\cdot \\tau}{\\sigma^2}
                        $$

                        拓展到共變異數矩陣為 $\\Sigma$ 的多資產組合，向量解為：

                        $$
                        \\mathbf{f}^* = \\gamma \\cdot \\Sigma^{-1}(\\boldsymbol{\\mu} - r_f \\mathbf{1} - \\mathbf{c})
                        $$

                        | 參數檔位 | 年化期望報酬 | 最大回撤估計 | 建議係數 |
                        | --- | ---: | ---: | :---: |
                        | Full Kelly | 24.8% | -34.2% | $\\gamma = 1.0$ |
                        | Half Kelly（推薦） | 18.6% | -15.9% | $\\gamma = 0.5$ |
                        | Quarter Kelly | 11.2% | -7.4% | $\\gamma = 0.25$ |

                        完整分 Cell 回測腳本已寫入：
                        📓 [analytics.ipynb](file:///Users/demo/Documents/analytics.ipynb)
                        """,
                        """
                        Accounting for slippage and turnover fee $c$, single-asset optimal leverage $f^*$ maximizes expected log growth:

                        $$
                        f^* = \\frac{\\mu - r_f - c \\cdot \\tau}{\\sigma^2}
                        $$

                        Extending to a correlated multi-asset universe with covariance $\\Sigma$:

                        $$
                        \\mathbf{f}^* = \\gamma \\cdot \\Sigma^{-1}(\\boldsymbol{\\mu} - r_f \\mathbf{1} - \\mathbf{c})
                        $$

                        | Regime | Expected CAGR | Est. Max Drawdown | Scalar |
                        | --- | ---: | ---: | :---: |
                        | Full Kelly | 24.8% | -34.2% | $\\gamma = 1.0$ |
                        | Half Kelly (Rec.) | 18.6% | -15.9% | $\\gamma = 0.5$ |
                        | Quarter Kelly | 11.2% | -7.4% | $\\gamma = 0.25$ |

                        Full notebook ready for native cell preview:
                        📓 [analytics.ipynb](file:///Users/demo/Documents/analytics.ipynb)
                        """,
                        """
                        スリッページと片道手数料率 $c$ を考慮すると、単一資産の最適レバレッジ $f^*$ は期待対数収益を最大化します：

                        $$
                        f^* = \\frac{\\mu - r_f - c \\cdot \\tau}{\\sigma^2}
                        $$

                        共分散行列 $\\Sigma$ を持つマルチアセットへ拡張するとベクトル解は以下になります：

                        $$
                        \\mathbf{f}^* = \\gamma \\cdot \\Sigma^{-1}(\\boldsymbol{\\mu} - r_f \\mathbf{1} - \\mathbf{c})
                        $$

                        | 設定 | 期待年率リターン | 最大ドローダウン予測 | 係数 |
                        | --- | ---: | ---: | :---: |
                        | Full Kelly | 24.8% | -34.2% | $\\gamma = 1.0$ |
                        | Half Kelly（推奨） | 18.6% | -15.9% | $\\gamma = 0.5$ |
                        | Quarter Kelly | 11.2% | -7.4% | $\\gamma = 0.25$ |

                        各セルをネイティブプレビューできるノートブックを保存しました：
                        📓 [analytics.ipynb](file:///Users/demo/Documents/analytics.ipynb)
                        """,
                        """
                        Kayma (slippage) ve tek yönlü işlem ücreti $c$ dikkate alındığında, tek varlık için optimal kaldıraç oranı $f^*$ beklenen logaritmik büyümeyi maksimize eder:

                        $$
                        f^* = \\frac{\\mu - r_f - c \\cdot \\tau}{\\sigma^2}
                        $$

                        Kovaryans matrisi $\\Sigma$ olan ilişkili çoklu varlık portföyüne genişletildiğinde vektör çözümü şöyledir:

                        $$
                        \\mathbf{f}^* = \\gamma \\cdot \\Sigma^{-1}(\\boldsymbol{\\mu} - r_f \\mathbf{1} - \\mathbf{c})
                        $$

                        | Kademe | Beklenen Yıllık Getiri | Tahmini Maks. Düşüş | Katsayı |
                        | --- | ---: | ---: | :---: |
                        | Full Kelly | %24,8 | -%34,2 | $\\gamma = 1.0$ |
                        | Half Kelly (Önerilen) | %18,6 | -%15,9 | $\\gamma = 0.5$ |
                        | Quarter Kelly | %11,2 | -%7,4 | $\\gamma = 0.25$ |

                        Hücre bazlı yerel önizlemeye hazır tam notebook kaydedildi:
                        📓 [analytics.ipynb](file:///Users/demo/Documents/analytics.ipynb)
                        """
                    ),
                    artifacts: [
                        [
                            "uri": "file:///Users/demo/Documents/analytics.ipynb",
                            "title": "analytics.ipynb",
                            "summary": Self.t("多资产凯利公式分档回测 Jupyter Notebook", "多資產凱利公式分檔回測 Jupyter Notebook", "Fractional Kelly multi-asset simulation notebook", "マルチアセット・ケリー配分シミュレーション Notebook", "Kısmi Kelly çoklu varlık simülasyon Jupyter Notebook'u"),
                            "userFacing": true
                        ]
                    ],
                    timestamp: isoAgo(minutes: 205)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 205),
            unread: false,
            pinned: false,
            modelId: "gemini-4-carbon-high",
            modelName: "Gemini 4 Carbon (High)",
            startedAt: isoAgo(minutes: 210),
            contextMeter: Self.meter(used: 88_400, maxTokens: 512_000, tps: 121.6, ttft: 5.2),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 16. CSS Safe-Area Bug Fix + Code Diff (Multigravity)
        let c08LoginStyle = Conversation(
            id: "demo-0008-login-style",
            title: Self.t("修复 Web 登录页安全区与暗黑对比度", "修復 Web 登入頁安全區與深色對比度", "Fix mobile safe-area & dark CSS", "Webログイン画面のSafe-Area・ダークCSS修正", "Mobil safe-area ve koyu mod CSS düzeltmesi", vi: "Sửa safe-area & CSS chế độ tối", ko: "모바일 Safe-Area 및 다크 CSS 수정", ptBR: "Corrigir safe-area móvel e CSS escuro", ru: "Фикс safe-area и тёмного CSS", es: "Corregir safe-area móvil y CSS oscuro", de: "Mobile Safe-Area & Dark-CSS fixen", fr: "Corriger safe-area mobile et CSS sombre", id: "Perbaiki safe-area seluler & CSS gelap", th: "แก้ safe-area มือถือและ CSS โหมดมืด", it: "Correggi safe-area mobile e CSS scuro", pl: "Popraw safe-area mobilny i ciemny CSS", ar: "إصلاح المنطقة الآمنة وتباين الوضع الداكن", uk: "Виправлення Safe Area і контрасту темної теми", he: "תיקון אזור בטוח וניגודיות במצב כהה", ms: "Pembaikan Kawasan Selamat & Kontras Mod Gelap"),
            workspaceName: "Multigravity",
            workspaceUri: "file:///Users/demo/Projects/antigravity-mobile",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("6秒", "6秒", "6s", "6秒", "6 sn"),
            messages: [
                Self.userMsg(
                    id: "c08-u0",
                    step: 0,
                    text: Self.t("iPhone 刘海屏 / 灵动岛机型打开 Web 登录页时，底部提交按钮被安全区遮挡，深色模式下输入框边框也太淡，帮忙修一下。", "iPhone 瀏海螢幕 / 動態島機型開啟 Web 登入頁時，底部提交按鈕被安全區遮擋，深色模式下輸入框邊框也太淡，幫忙修一下。", "On Dynamic Island iPhones, the web login CTA overlaps the home indicator and input borders fade out in Dark Mode.", "Dynamic Island 搭載の iPhone で Web ログイン画面を開くと、下部の送信ボタンがホームバーと重なり、ダークモードでは入力枠の線も薄すぎるので直して。", "Dynamic Island'lı iPhone'larda Web giriş sayfasındaki gönder düğmesi alt güvenli alanla çakışıyor ve Koyu Mod'da giriş kutusu kenarlıkları çok silik kalıyor; düzeltir misin?"),
                    timestamp: isoAgo(minutes: 280)
                ),
                Self.toolMsg(
                    id: "c08-t1",
                    step: 1,
                    tools: ["read_file", "edit_file"],
                    thinking: Self.t("检查 web/src/styles/login.css 的视口高度与暗黑配色 token，替换为 100dvh 与 safe-area-inset-bottom。", "檢查 web/src/styles/login.css 的視埠高度與深色配色 token，替換為 100dvh 與 safe-area-inset-bottom。", "Inspecting login.css viewport height and dark-mode border contrast; switching to 100dvh and safe-area-inset-bottom.", "`login.css` のビューポート高とダークモード枠線を確認し、`100dvh` と `safe-area-inset-bottom` に修正します。", "login.css görünüm yüksekliği ve koyu mod kenarlık kontrastı inceleniyor; 100dvh ve safe-area-inset-bottom kullanımına geçiliyor."),
                    thinkingDuration: "1.9s",
                    toolDetails: [
                        ["name": "read_file", "summary": "web/src/styles/login.css (L1-L92)", "status": "done", "duration": "0.1s", "stepIndex": 1],
                        ["name": "edit_file", "summary": "web/src/styles/login.css (+11/-3)", "status": "done", "duration": "0.2s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c08-a2",
                    step: 2,
                    model: "gemini-3.8-flash-high",
                    modelName: "Gemini 3.8 Flash (High)",
                    text: Self.t(
                        """
                        已修复 `web/src/styles/login.css` 两处样式兼容性问题：

                        - **安全区适配**：底部操作栏改为 `padding-bottom: calc(20px + env(safe-area-inset-bottom))`，并开启 `100dvh` 视口高度避免软键盘顶起错位。
                        - **深色模式对比度**：增加 `@media (prefers-color-scheme: dark)` 输入框边框 `rgba(255, 255, 255, 0.22)`，聚焦态使用品牌蓝高光环。
                        """,
                        """
                        已修復 `web/src/styles/login.css` 兩處樣式相容性問題：

                        - **安全區版面調整**：底部操作列改為 `padding-bottom: calc(20px + env(safe-area-inset-bottom))`，並啟用 `100dvh` 視埠高度避免虛擬鍵盤頂起錯位。
                        - **深色模式對比度**：新增 `@media (prefers-color-scheme: dark)` 輸入框邊框 `rgba(255, 255, 255, 0.22)`，聚焦態採用品牌藍高光環。
                        """,
                        """
                        Updated `web/src/styles/login.css` to fix both issues:

                        - **Safe-Area Padding**: Applied `padding-bottom: calc(20px + env(safe-area-inset-bottom))` and `min-height: 100dvh` for keyboard resize stability.
                        - **Dark Mode Contrast**: Bumped `@media (prefers-color-scheme: dark)` input border alpha to `0.22` with a crisp focus ring.
                        """,
                        """
                        `web/src/styles/login.css` の 2 点を修正しました：

                        - **セーフエリア対応**：下部バーに `padding-bottom: calc(20px + env(safe-area-inset-bottom))` と `min-height: 100dvh` を適用し、キーボード表示時のズレを防止。
                        - **ダークモード視認性**：`@media (prefers-color-scheme: dark)` の入力枠線を `rgba(255, 255, 255, 0.22)` に引き上げ、フォーカスリングを追加。
                        """,
                        """
                        Her iki sorunu gidermek için `web/src/styles/login.css` güncellendi:

                        - **Safe-Area Boşluğu**: Alt işlem çubuğuna `padding-bottom: calc(20px + env(safe-area-inset-bottom))` ve klavye açılışında kaymayı önlemek için `min-height: 100dvh` eklendi.
                        - **Koyu Mod Kontrastı**: `@media (prefers-color-scheme: dark)` altında giriş kutusu kenarlık opaklığı `rgba(255, 255, 255, 0.22)` düzeyine çıkarıldı ve belirgin odak halkası eklendi.
                        """
                    ),
                    timestamp: isoAgo(minutes: 277)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 277),
            unread: false,
            pinned: false,
            modelId: "gemini-3.8-flash-high",
            modelName: "Gemini 3.8 Flash (High)",
            startedAt: isoAgo(minutes: 280),
            contextMeter: Self.meter(used: 42_900, maxTokens: 512_000, tps: 184.0, ttft: 1.4),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/web/src/styles/login.css",
                    fileName: "web/src/styles/login.css",
                    actionType: "MODIFY",
                    additions: 11,
                    deletions: 3,
                    diffLines: [
                        ("DELETE", "  min-height: 100vh;"),
                        ("DELETE", "  padding-bottom: 20px;"),
                        ("INSERT", "  min-height: 100dvh;"),
                        ("INSERT", "  padding-bottom: calc(20px + env(safe-area-inset-bottom));"),
                        ("INSERT", "@media (prefers-color-scheme: dark) { .auth-input { border-color: rgba(255,255,255,0.22); } }")
                    ]
                )
            ],
            chapters: []
        )

        // 17. Pure Chat: Weekend Travel Itinerary
        let c09Chat = Conversation(
            id: "demo-0009-chat",
            title: Self.t("杭州西湖三日慢游行程", "日月潭與鹿谷茶鄉三日慢旅", "3-day Lake Tahoe & Napa itinerary", "京都・宇治 2泊3日のんびり家族旅行プラン", "Urla ve Çeşme 3 günlük sakin gezi planı", vi: "Lịch trình 3 ngày Lake Tahoe & Napa", ko: "레이크 타호·나파 2박 3일 여행 일정", ptBR: "Roteiro de 3 dias em Lake Tahoe e Napa", ru: "Маршрут на 3 дня: Тахо и Напа", es: "Itinerario de 3 días: Tahoe y Napa", de: "3-Tage-Route Lake Tahoe & Napa", fr: "Itinéraire 3 jours : Lake Tahoe et Napa", id: "Rencana perjalanan 3 hari Lake Tahoe & Napa", th: "แผนเที่ยว 3 วัน Lake Tahoe และ Napa", it: "Itinerario 3 giorni: Lake Tahoe e Napa", pl: "3-dniowy plan podróży: Lake Tahoe i Napa", ar: "برنامج رحلة 3 أيام إلى Lake Tahoe وNapa", uk: "3-денний маршрут до Lake Tahoe та Napa", he: "מסלול טיול ל-3 ימים ב-Lake Tahoe ו-Napa", ms: "Itinerari 3 Hari ke Lake Tahoe & Napa"),
            workspaceName: "Chat",
            workspaceUri: "",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("4秒", "4秒", "4s", "4秒", "4 sn"),
            messages: [
                Self.userMsg(
                    id: "c09-u0",
                    step: 0,
                    text: Self.t("下周末带爸妈去杭州玩三天两晚，不想太赶，想吃点地道的杭帮菜、逛逛西湖与茶园，帮我排一份舒适行程。", "下週末帶爸媽去南投日月潭玩三天兩夜，不想太趕，想吃在地料理、沿著湖畔散步再逛茶園，幫我排一份舒適行程。", "Plan a relaxed 3-day weekend trip with parents around Lake Tahoe & Napa: easy scenic walks, local dining, and tea/vineyard stops without rushing.", "来週末に両親と京都へ 2 泊 3 日で行きます。歩き疲れすぎないペースで、京料理や静かなお寺、宇治茶を楽しめるゆったりプランを組んで。", "Gelecek hafta sonu annem ve babamla Urla ve Çeşme'ye 3 günlük bir gezi planlıyoruz. Yorucu olmadan sahilde yürüyüş, güzel Ege mutfağı ve bağ rotası içeren rahat bir program hazırlar mısın?"),
                    timestamp: isoAgo(minutes: 420)
                ),
                Self.agentMsg(
                    id: "c09-a1",
                    step: 1,
                    model: "gemini-3.8-flash-high",
                    modelName: "Gemini 3.8 Flash (High)",
                    text: Self.t(
                        """
                        为你规划了一份节奏舒缓、兼顾西湖人文与茶山清净的 **杭州 3 天 2 晚舒适版行程**：

                        ### Day 1 · 西湖北线漫步（住湖滨 / 曲院风荷附近）
                        - **上午**：曲院风荷 → 苏堤北段慢慢走，避开中午晒段（可随时搭景区观光车）。
                        - **午餐**：楼外楼或知味观总店（东坡肉、西湖醋鱼、龙井虾仁，建议 11:15 前拿号）。
                        - **下午**：孤山公园 + 西泠印社小坐喝茶，傍晚在断桥看夕阳。

                        ### Day 2 · 灵隐禅意与龙井茶香
                        - **08:30**：趁人少游览飞来峰与灵隐寺，平缓步行 2 小时即可。
                        - **下午**：打车去**梅家坞 / 龙井村**，挑一家茶农小院泡一壶明前狮峰龙井、吃农家竹林土鸡煲。
                        - **晚上**：城隍阁或河坊街走走消化食，不必硬挤网红点。

                        ### Day 3 · 运河慢生活与返程
                        - **上午**：小河直街 / 桥西历史街区喝咖啡散步，逛刀剪剑博物馆。
                        - **伴手礼**：知味观现烤鲜肉月饼、狮峰龙井散茶（按克买更鲜）。

                        **出行贴士**：带一把晴雨两用伞和防滑平底鞋；苏堤、灵隐景区步行石板路偏多，景区观光车按段招手即停，带长辈非常省力。
                        """,
                        """
                        為你規劃了一份節奏舒緩、兼顧湖光山色與茶鄉清幽的 **日月潭與鹿谷茶鄉 3 天 2 夜舒適版行程**：

                        ### Day 1 · 日月潭北岸慢步（住水社碼頭／向山附近）
                        - **上午**：沿著向山自行車道與涵碧步道慢慢散步，坡度平緩、避開正午日曬（也可隨時搭環湖遊艇）。
                        - **午餐**：水社老街在地邵族風味餐（總統魚、阿薩姆紅茶控肉、山蘇，建議 11:30 前入座）。
                        - **下午**：向山遊客中心喝杯日月潭紅茶歇腳，傍晚在耶穌堂周邊欣賞湖面夕陽。

                        ### Day 2 · 溪頭森呼吸與鹿谷茶香
                        - **08:30**：趁清晨人少前往溪頭自然教育園區，走平坦的大學池林道約 2 小時即可。
                        - **下午**：驅車前往**鹿谷凍頂茶區**，挑一家在地茶農茶坊現泡一壺高山烏龍、品嚐竹筍土雞鍋。
                        - **晚上**：在妖怪村或溫泉會館悠閒散步泡湯，不必趕場打卡熱門景點。

                        ### Day 3 · 車埕木業小鎮與返程
                        - **上午**：走訪車埕老街、儲木池湖畔喝咖啡散步，逛木業展示館。
                        - **伴手禮**：日月潭台茶 18 號紅玉紅茶、鹿谷手工茶梅與炭焙烏龍茶葉。

                        **出行小叮嚀**：山區早晚溫差較大，建議攜帶輕薄防風外套與防滑平底鞋；步道以木棧道與柏油路為主，搭配環湖巴士或包車，帶長輩出遊相當輕鬆省力。
                        """,
                        """
                        Here is an unhurried **3-Day Lake Tahoe & Napa Weekend Itinerary** tailored for easy walking:

                        ### Day 1 · Emerald Bay & Lakeside Promenade
                        - **Morning**: Drive the West Shore scenic overlook with short flat boardwalk stops at Vikingsholm overlook.
                        - **Lunch**: Book an early 11:30 AM lakefront table in Tahoe City for seasonal California fare.
                        - **Sunset**: Relax on the deck at Commons Beach before checking in.

                        ### Day 2 · Morning Forest Stroll & Valley Tastings
                        - **08:30 AM**: Beat the crowds with an easy paved walk along the Truckee River path.
                        - **Afternoon**: Cross over to Napa Valley for a seated estate tasting and shaded courtyard lunch.
                        - **Evening**: Unhurried dinner in downtown Yountville.

                        ### Day 3 · Roastery Coffee & Departure
                        - **Morning**: Grab pour-over coffee, browse Oxbow Public Market for artisan olive oil and local pastries, then head home.

                        **Travel Tip**: Pack layered jackets for cool lakeside mornings and cushioned walking shoes for cobblestone market walkways.
                        """,
                        """
                        ご両親と無理なく回れる **京都・宇治 2 泊 3 日ゆったりプラン** を作成しました：

                        ### 1日目 · 南禅寺周辺と鴨川さんぽ
                        - **午前**：南禅寺・哲学の道を平坦ルートでゆっくり散策（疲れたらすぐタクシー移動できる動線）。
                        - **昼食**：11:15 早め予約で湯豆腐と季節の京おばんざいランチ。
                        - **夕方**：鴨川沿いの甘味処でひと休みしてからチェックイン。

                        ### 2日目 · 朝の大原と宇治の茶房めぐり
                        - **08:30**：混雑前に三千院の苔庭を 2 時間ほど静かに散策。
                        - **午後**：宇治へ移動し、老舗茶舗で挽きたて抹茶と茶そばを堪能。
                        - **夜**：先斗町の落ち着いた個室で京懐石。

                        ### 3日目 · 朝カフェとお土産選び
                        - **午前**：堀川周辺のロースタリーでハンドドリップ珈琲、京都駅で宇治新茶や生八ツ橋を購入して帰路へ。

                        **旅のメモ**：石畳が多いためクッション性の高い靴と晴雨兼用傘があると安心です。
                        """,
                        """
                        Ailenizle yorulmadan, Ege lezzetleri ve sakin yürüyüş rotalarıyla keyifle gezebileceğiniz **3 Günlük Urla & Çeşme Gezi Planı**:

                        ### 1. Gün · Urla İskele ve Sanat Sokağı
                        - **Sabah**: Urla İskele sahilinde düz ve rahat bir yürüyüş, ardından deniz kenarında serpme Ege kahvaltısı.
                        - **Öğle**: Sanat Sokağı'nda kısa bir gezinti ve yöresel ot yemekleriyle sakin bir öğle yemeği (12:00 öncesi gitmek rahat yer bulmanızı sağlar).
                        - **Akşamüstü**: Karantina Adası manzarasına karşı Türk kahvesi molası ve gün batımı.

                        ### 2. Gün · Urla Bağ Yolu ve Zeytinyağı Kültürü
                        - **09:00**: Kalabalık başlamadan Klazomenai Zeytinyağı İşliği ve Köstem Zeytinyağı Müzesi'ni rahat tempoda ziyaret.
                        - **Öğle**: **Urla Bağ Yolu** üzerindeki gölgeli bir bağ evinde tadım ve uzun öğle yemeği.
                        - **Akşam**: Çeşme'ye geçiş ve marinada hafif bir akşam yürüyüşü.

                        ### 3. Gün · Alaçatı Sabahı ve Dönüş
                        - **Sabah**: Kalabalık olmadan Alaçatı taş sokaklarında sabah kahvesi, damla sakızlı kurabiye ve yerel zeytinyağı alışverişi sonrası dönüş.

                        **Gezi İpucu**: Akşamları sahil esintisi için ince bir hırka ve taş sokaklar için yumuşak tabanlı rahat yürüyüş ayakkabısı almanız iyi olur.
                        """
                    ),
                    timestamp: isoAgo(minutes: 416)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 416),
            unread: false,
            pinned: false,
            modelId: "gemini-3.8-flash-high",
            modelName: "Gemini 3.8 Flash (High)",
            startedAt: isoAgo(minutes: 420),
            contextMeter: Self.meter(used: 18_400, maxTokens: 512_000, tps: 192.4, ttft: 1.1),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        conversations = [
            c17CmdApproval,
            c01Upload,
            c12Swarm,
            c13WorkflowApproval,
            c05Redesign,
            c11Workflow,
            c10Turns,
            c03Migration,
            c02Login500,
            c04Sales,
            c14Running,
            c06Invoice,
            c15Overflow,
            c07Python,
            c16Notebook,
            c08LoginStyle,
            c09Chat,
            sub1,
            sub2,
            sub3
        ]
    }

    static func seedDrafts() {
        CacheManager.shared.saveDraft(
            key: "demo-0007-python",
            text: Self.t("另外如果把 pandas 预处理也换成 polars，内存峰值还能压低多少？", "另外如果把 pandas 前處理也換成 Polars，記憶體峰值還能壓低多少？", "How much lower would peak memory go if we also switch pandas preprocessing to Polars?", "ちなみに pandas の前処理も Polars に置き換えたら、ピークメモリはどれくらい下がる？", "pandas ön işlemesini de Polars'a geçirsek tepe bellek tüketimi ne kadar daha düşer?")
        )
        CacheManager.shared.setPinned(cascadeId: "demo-0017-cmd-approval", pinned: true)
        CacheManager.shared.setPinned(cascadeId: "demo-0001-upload", pinned: true)
    }

    // MARK: - Helpers & Generated Sample Assets

    private static func meter(
        used: Int64,
        maxTokens: Int64 = 512_000,
        tps: Double,
        ttft: Double,
        isOverflow: Bool = false
    ) -> ContextMeterItem {
        let pct = min(100.0, (Double(used) / Double(maxTokens) * 1000.0).rounded() / 10.0)
        // Authentic Antigravity prompt-cache split (~88% cache read, ~9% fresh input, ~2% output, ~1% thinking)
        let cacheRead = Int64(Double(used) * 0.88)
        let input = Int64(Double(used) * 0.092)
        let output = Int64(Double(used) * 0.020)
        let thinking = max(240, used - cacheRead - input - output)
        return ContextMeterItem(
            usedTokens: used,
            maxTokens: maxTokens,
            percentage: pct,
            inputTokens: input,
            outputTokens: output,
            cacheReadTokens: cacheRead,
            thinkingTokens: thinking,
            timeToFirstTokenSec: ttft,
            streamingDurationSec: max(2.2, Double(output) / max(1.0, tps)),
            tokensPerSecond: tps,
            isOverflow: isOverflow,
            errorKind: isOverflow ? "context_overflow" : "none"
        )
    }

    private static func demoGitState(
        branch: String,
        ahead: Int,
        modifiedCount: Int,
        prTitle: String,
        prNumber: Int,
        prState: String
    ) -> DemoGitState {
        let paths = [
            "ios/Multigravity/Services/RetryPolicy.swift",
            "internal/gateway/attachments.go",
            "ios/Multigravity/Models/DraftStore.swift"
        ]
        let modifiedFiles: [[String: Any]] = (0..<modifiedCount).map { idx in
            [
                "path": paths[idx % paths.count],
                "index": " ",
                "worktree": "M",
                "status": "MODIFIED",
                "staged": false
            ]
        }
        return DemoGitState(
            repoName: "antigravity-mobile",
            branch: branch,
            upstream: "origin/\(branch)",
            ahead: ahead,
            behind: 0,
            detached: false,
            files: modifiedFiles,
            githubTarget: [
                "host": "github.com",
                "owner": "multigravity-demo",
                "repo": "antigravity-mobile",
                "branch": branch
            ],
            pullRequests: [
                [
                    "host": "github.com",
                    "owner": "multigravity-demo",
                    "repo": "antigravity-mobile",
                    "number": prNumber,
                    "title": prTitle,
                    "state": prState,
                    "url": "https://github.com/multigravity-demo/antigravity-mobile/pull/\(prNumber)",
                    "authorLogin": "alex-dev",
                    "headRefName": branch,
                    "baseRefName": "main"
                ]
            ]
        )
    }

    /// 100% aligned with `SwarmSnapshot` (`SwarmModels.swift` & `internal/proxy/swarm.go`)
    /// Activates `SwarmBannerView`, `SwarmPixelBeeView` (Hive), `SwarmGraphTabView`, and live board.
    private static func initialSwarmSnapshot(minutesAgo m: Double) -> [String: Any] {
        let cid = "demo-0012-swarm"
        let title = Self.t("离线草稿冲突合并小队", "離線草稿衝突合併小隊", "Offline Draft Merge Squad", "オフライン下書き競合マージ小隊", "Çevrimdışı Taslak Birleştirme Ekibi", vi: "Đội hợp nhất bản nháp ngoại tuyến", ko: "오프라인 초안 병합 스쿼드", ptBR: "Squad de Merge de Rascunho Offline", ru: "Команда слияния черновиков", es: "Equipo de fusión de borradores", de: "Offline-Entwurf-Merge-Team", fr: "Équipe fusion des brouillons", id: "Tim Gabung Draf Offline", th: "ทีมผสานฉบับร่างออฟไลน์", it: "Team merge bozze offline", pl: "Zespół scalania szkiców offline", ar: "فريق دمج المسودات دون اتصال", uk: "Swarm злиття офлайн-чернеток", he: "צוות Swarm למיזוג טיוטות אופליין", ms: "Swarm Gabungan Draf Luar Talian")
        let headline = Self.t("Go CAS 乐观锁 + iOS 三路合并并行攻坚", "Go CAS 樂觀鎖 + iOS 三路合併並行開發", "Go CAS versioning + iOS 3-way draft merge", "Go 楽観ロック＋iOS 3-way マージ並列進行中", "Go CAS sürümleme + iOS 3 yönlü taslak birleştirme", vi: "Go CAS phiên bản + gộp 3 chiều trên iOS", ko: "Go CAS 낙관적 락 + iOS 3-way 초안 병합", ptBR: "Go CAS otimista + merge 3 vias no iOS", ru: "Go CAS-версии + 3-way слияние в iOS", es: "Versionado Go CAS + fusión 3 vías iOS", de: "Go-CAS-Versionierung + iOS 3-Wege-Merge", fr: "Versionnage Go CAS + fusion 3 voies iOS", id: "Versi Go CAS + gabung 3 arah iOS", th: "Go CAS เวอร์ชัน + ผสาน 3 ทางบน iOS", it: "Versioning Go CAS + merge a 3 vie iOS", pl: "Wersjonowanie Go CAS + trójstronne scalanie iOS", ar: "إصدارات Go CAS + دمج ثلاثي على iOS", uk: "Версіонування Go CAS + 3-стороннє злиття iOS", he: "ניהול גרסאות Go CAS + מיזוג תלת-כיווני ב-iOS", ms: "Versi Go CAS + Gabungan 3 Hala iOS")
        return [
            "cascadeId": cid,
            "coordinatorId": cid,
            "title": title,
            "etag": "swarm-demo-v6",
            "brief": [
                "active": true,
                "coordinatorId": cid,
                "title": title,
                "phase": Self.t("阶段 2/3 · 并行实现与验证", "階段 2/3 · 並行實作與驗證", "Phase 2/3 · Parallel Build & Verify", "フェーズ 2/3 · 並列実装＆検証", "Aşama 2/3 · Paralel Geliştirme ve Doğrulama", vi: "Giai đoạn 2/3 · Triển khai & kiểm thử", ko: "단계 2/3 · 병렬 구현 및 검증", ptBR: "Fase 2/3 · Build e validação paralelos", ru: "Этап 2/3 · Параллельная сборка и тесты", es: "Fase 2/3 · Desarrollo y validación", de: "Phase 2/3 · Parallel bauen & prüfen", fr: "Phase 2/3 · Développement et validation", id: "Fase 2/3 · Bangun & Verifikasi Paralel", th: "ระยะ 2/3 · พัฒนาและตรวจสอบแบบขนาน", it: "Fase 2/3 · Sviluppo e verifica paralleli", pl: "Faza 2/3 · Równoległa budowa i weryfikacja", ar: "المرحلة 2/3 · بناء وتحقق متوازيان", uk: "Етап 2/3 · Паралельна збірка та перевірка", he: "שלב 2/3 · בנייה ואימות במקביל", ms: "Peringkat 2/3 · Binaan & Pengesahan Selari"),
                "headline": headline,
                "workingCount": 2,
                "totalMembers": 4,
                "latestSeq": 6,
                "attentionCount": 0
            ],
            "members": [
                [
                    "name": "coordinator",
                    "conversationId": cid,
                    "model": "gemini-pro-orchestrator-neon",
                    "role": "coordinator",
                    "wakeMode": "mentions",
                    "lastReadSeq": 6,
                    "lastNudgedSeq": 6,
                    "killed": false,
                    "status": "waiting",
                    "lastActivity": Self.t("等待 @ios-ui 合流后统一验收", "等待 @ios-ui 匯合後統一驗收", "Waiting for @ios-ui patch before final merge", "@ios-ui の完了待ちで最終検証準備中", "Nihai birleştirme öncesi @ios-ui yaması bekleniyor"),
                    "activityKind": "board",
                    "steps": 18,
                    "posts": 3,
                    "lastPostSeq": 5,
                    "workspaceMode": "inherit",
                    "roleWorker": false,
                    "unreadCount": 0,
                    "isCurrent": true
                ],
                [
                    "name": "backend",
                    "conversationId": "demo-swarm-backend",
                    "model": "gemini-4-neon-high",
                    "role": "worker",
                    "wakeMode": "working",
                    "lastReadSeq": 5,
                    "lastNudgedSeq": 5,
                    "killed": false,
                    "status": "working",
                    "lastActivity": Self.t("运行 go test -race ./internal/proxy/...", "執行 go test -race ./internal/proxy/...", "Running go test -race ./internal/proxy/...", "go test -race ./internal/proxy/... 実行中", "go test -race ./internal/proxy/... çalıştırılıyor"),
                    "activityKind": "tool",
                    "steps": 14,
                    "posts": 2,
                    "lastPostSeq": 4,
                    "workspace": "/Users/demo/.gemini/antigravity/worktrees/swarm-backend",
                    "workspaceMode": "share",
                    "roleWorker": false,
                    "unreadCount": 1,
                    "isCurrent": false
                ],
                [
                    "name": "ios-ui",
                    "conversationId": "demo-swarm-ios-ui",
                    "model": "claude-opus-5-5-high",
                    "role": "worker",
                    "wakeMode": "working",
                    "lastReadSeq": 5,
                    "lastNudgedSeq": 5,
                    "killed": false,
                    "status": "working",
                    "lastActivity": Self.t("完善 DraftStore.mergeRemote 三路合并 UI", "完善 DraftStore.mergeRemote 三路合併 UI", "Refining DraftStore.mergeRemote 3-way merge banner", "DraftStore.mergeRemote 3-way マージ UI を実装中", "DraftStore.mergeRemote 3 yönlü birleştirme çubuğu iyileştiriliyor"),
                    "activityKind": "edit",
                    "steps": 11,
                    "posts": 1,
                    "lastPostSeq": 3,
                    "workspace": "/Users/demo/.gemini/antigravity/worktrees/swarm-ios-ui",
                    "workspaceMode": "share",
                    "roleWorker": false,
                    "unreadCount": 1,
                    "isCurrent": false
                ],
                [
                    "name": "verifier",
                    "conversationId": "demo-swarm-verifier",
                    "model": "gemini-4-hydrogen-high",
                    "role": "worker",
                    "wakeMode": "mentions",
                    "lastReadSeq": 6,
                    "lastNudgedSeq": 6,
                    "killed": false,
                    "status": "waiting",
                    "lastActivity": Self.t("Go 补丁交叉审校通过，待测 iOS 合并流", "Go 補丁交叉審查通過，待測 iOS 合併流程", "Go CAS diff approved; ready to verify iOS merge", "Go 差分レビュー通過・iOS 側検証待機中", "Go CAS diff'i onaylandı; iOS birleştirme akışı doğrulamaya hazır"),
                    "activityKind": "review",
                    "steps": 9,
                    "posts": 1,
                    "lastPostSeq": 6,
                    "workspaceMode": "inherit",
                    "roleWorker": false,
                    "unreadCount": 0,
                    "isCurrent": false
                ]
            ],
            "messages": [
                [
                    "seq": 1,
                    "agent": "coordinator",
                    "text": Self.t("@backend 负责在 `/api/v1/drafts` 加入 `version` 乐观锁与 409 快照；@ios-ui 负责 `DraftStore` 三路合并横幅；@verifier 负责双端交叉审计。", "@backend 負責在 `/api/v1/drafts` 加入 `version` 樂觀鎖與 409 快照；@ios-ui 負責 `DraftStore` 三路合併橫幅；@verifier 負責雙端交叉稽核。", "@backend owns `/api/v1/drafts` optimistic `version` CAS + 409 snapshots; @ios-ui owns `DraftStore` 3-way merge banner; @verifier runs independent audit.", "@backend は `/api/v1/drafts` の `version` 楽観ロックと 409 スナップショット、@ios-ui は `DraftStore` 3-way マージ UI、@verifier は相互監査をお願いします。", "@backend `/api/v1/drafts` iyimser `version` CAS + 409 anlık görüntüsünden sorumlu; @ios-ui `DraftStore` 3 yönlü birleştirme çubuğunu üstleniyor; @verifier bağımsız çapraz denetim yapıyor."),
                    "time": iso(Date().addingTimeInterval(-(m + 14) * 60)),
                    "channel": "board",
                    "mentions": ["backend", "ios-ui", "verifier"]
                ],
                [
                    "seq": 2,
                    "agent": "backend",
                    "text": Self.t("已完成 `drafts_cas.go` 版本自增校验与 `409 Conflict` 快照载荷，12 项单测全绿，请 @verifier 先行审校。", "已完成 `drafts_cas.go` 版本遞增驗證與 `409 Conflict` 快照內容，12 項單元測試全數通過，請 @verifier 先行審查。", "Implemented `drafts_cas.go` CAS check & `409 Conflict` payload (12/12 tests green). Ready for @verifier review.", "`drafts_cas.go` の楽観ロックと `409 Conflict` 応答を実装（12/12 テスト通過）。@verifier 先行レビューお願いします。", "`drafts_cas.go` CAS sürüm kontrolü ve `409 Conflict` yükü tamamlandı (12/12 test yeşil). @verifier incelemesine hazır."),
                    "time": iso(Date().addingTimeInterval(-(m + 10) * 60)),
                    "channel": "board",
                    "mentions": ["coordinator", "verifier"]
                ],
                [
                    "seq": 3,
                    "agent": "ios-ui",
                    "text": Self.t("已接入 `DraftStore.mergeRemote`，断网重连自动保留未发送长文草稿，正在补齐暗黑模式对比度细节。", "已接入 `DraftStore.mergeRemote`，斷線重連自動保留未傳送長文草稿，正在微調深色模式對比度細節。", "Wired `DraftStore.mergeRemote` so unsent long drafts survive disconnects; polishing dark-mode merge banner contrast.", "`DraftStore.mergeRemote` を接続し、切断復帰時も未送信長文を保持できるようにしました。ダークモード視認性を仕上げ中です。", "Gönderilmemiş uzun taslakların bağlantı kopmalarında korunması için `DraftStore.mergeRemote` bağlandı; koyu mod birleştirme çubuğu kontrastı iyileştiriliyor."),
                    "time": iso(Date().addingTimeInterval(-(m + 7) * 60)),
                    "channel": "board",
                    "mentions": ["coordinator"]
                ],
                [
                    "seq": 4,
                    "agent": "backend",
                    "text": Self.t("正在补充 32 并发 goroutine 写入的 `-race` 压测，确保零脏读。", "正在補充 32 並行 goroutine 寫入的 `-race` 壓測，確保零髒讀。", "Adding a 32-goroutine concurrent write `-race` stress test to rule out lost updates.", "32 goroutine 同時書き込みの `-race` ストレステストを追加検証中です。", "Güncelleme kaybını önlemek için 32 goroutine'li eşzamanlı yazma `-race` stres testi ekleniyor."),
                    "time": iso(Date().addingTimeInterval(-(m + 5) * 60)),
                    "channel": "board",
                    "mentions": ["coordinator"]
                ],
                [
                    "seq": 5,
                    "agent": "coordinator",
                    "text": Self.t("@verifier 收到，Go 压测与 @ios-ui 合并横幅就绪后合入 PR #418 跑全量回归。", "@verifier 收到，Go 壓測與 @ios-ui 合併橫幅就緒後合併至 PR #418 執行全量迴歸。", "@verifier Copy that — once Go stress tests and @ios-ui banner land, we'll run full regression on PR #418.", "@verifier 了解です。Go 負荷テストと @ios-ui の改修が揃い次第 PR #418 で全体回帰を回します。", "@verifier Anlaşıldı — Go stres testleri ve @ios-ui çubuğu tamamlanır tamamlanmaz PR #418 üzerinde tam regresyon çalıştıracağız."),
                    "time": iso(Date().addingTimeInterval(-(m + 3) * 60)),
                    "channel": "board",
                    "mentions": ["verifier", "ios-ui"]
                ],
                [
                    "seq": 6,
                    "agent": "verifier",
                    "text": Self.t("Go 乐观锁补丁审校通过 ✅ 无锁泄漏、边界条件完备；正在待命验收 iOS 侧增量 Diff。", "Go 樂觀鎖補丁審查通過 ✅ 無鎖外洩、邊界條件完備；正在待命驗收 iOS 端增量 Diff。", "Go CAS patch verified ✅ Zero lock leaks and solid edge-case handling; standing by for iOS diff.", "Go 楽観ロック差分を承認 ✅ デッドロック・境界値とも問題なし。iOS 側の最終差分待ちです。", "Go CAS yaması doğrulandı ✅ Sıfır kilit sızıntısı ve sağlam uç durum yönetimi; iOS diff'i bekleniyor."),
                    "time": iso(Date().addingTimeInterval(-m * 60)),
                    "channel": "board",
                    "mentions": ["coordinator"]
                ]
            ],
            "plan": [
                "goal": [
                    "title": title,
                    "line": headline
                ],
                "tasks": [
                    "backend": Self.t("实现 /api/v1/drafts 乐观锁与 -race 并发验证", "實作 /api/v1/drafts 樂觀鎖與 -race 並行驗證", "Implement /api/v1/drafts CAS & -race stress tests", "/api/v1/drafts 楽観ロックと -race 負荷検証", "/api/v1/drafts CAS ve -race stres testlerini uygula"),
                    "ios-ui": Self.t("接入 DraftStore 三路合并与断连持久草稿", "接入 DraftStore 三路合併與斷線持久草稿", "Wire DraftStore 3-way merge & offline persistence", "DraftStore 3-way マージと下書き永続化", "DraftStore 3 yönlü birleştirme ve çevrimdışı kalıcılığı bağla"),
                    "verifier": Self.t("双端交叉代码审计与 PR #418 门禁核验", "雙端交叉程式碼稽核與 PR #418 品質核驗", "Cross-review backend + iOS patches for PR #418", "両端クロスレビューと PR #418 品質確認", "PR #418 için backend + iOS yamalarını çapraz incele")
                ],
                "threads": [
                    [
                        "id": "t-cas-protocol",
                        "title": Self.t("协议与服务端 CAS", "協定與伺服器端 CAS", "Gateway CAS Protocol", "ゲートウェイ楽観ロック", "Gateway CAS Protokolü"),
                        "goal": Self.t("防止多端同时编辑互相覆盖未发草稿", "防止多裝置同時編輯互相覆寫未傳送草稿", "Prevent cross-device draft overwrites", "複数端末間の下書き上書きを防止", "Cihazlar arası taslak üzerine yazılmasını önle"),
                        "tasks": ["backend", "verifier"]
                    ],
                    [
                        "id": "t-ios-merge",
                        "title": Self.t("iOS 三路合并体验", "iOS 三路合併體驗", "iOS 3-Way Merge UX", "iOS 3-way マージ UX", "iOS 3 Yönlü Birleştirme UX"),
                        "goal": Self.t("断网重连零丢字、轻触合并冲突", "斷線重連零遺失、輕觸合併衝突", "Zero lost drafts on reconnect with 1-tap merge", "切断復帰時の消失ゼロとワンタップ統合", "Yeniden bağlanmada sıfır taslak kaybı ve tek dokunuşla birleştirme"),
                        "tasks": ["ios-ui", "verifier"]
                    ]
                ]
            ],
            "view": [
                "version": "1",
                "as_of_seq": 6,
                "updated_at": iso(Date().addingTimeInterval(-m * 60)),
                "headline": headline,
                "goal": [
                    "title": title,
                    "line": headline
                ],
                "running_summary": Self.t("2 名成员并行编码验证中，服务端 CAS 已过审", "2 名成員並行開發驗證中，伺服器端 CAS 已過審", "2 workers actively building & verifying; Go CAS approved", "2 名が並列実装・検証中、Go CAS はレビュー承認済み", "2 worker aktif kodlama ve doğrulamada; Go CAS onaylandı"),
                "phase": [
                    "label": Self.t("并行实现与验证", "並行實作與驗證", "Parallel Build & Verify", "並列実装＆検証", "Paralel Geliştirme ve Doğrulama", vi: "Triển khai & kiểm thử song song", ko: "병렬 구현 및 검증", ptBR: "Build e validação paralelos", ru: "Параллельная сборка и проверка", es: "Desarrollo y validación en paralelo", de: "Parallel bauen & prüfen", fr: "Développement et validation parallèles", id: "Bangun & Verifikasi Paralel", th: "พัฒนาและตรวจสอบแบบขนาน", it: "Sviluppo e verifica paralleli", pl: "Równoległa budowa i weryfikacja", ar: "بناء وتحقق متوازيان", uk: "Паралельна збірка та перевірка", he: "בנייה ואימות במקביל", ms: "Binaan & Pengesahan Selari"),
                    "index": 2,
                    "total": 3
                ],
                "attention": [],
                "workstreams": [
                    [
                        "id": "ws-backend",
                        "title": Self.t("Go CAS 乐观锁与并发压测", "Go CAS 樂觀鎖與並行壓測", "Go CAS Locking & Race Tests", "Go 楽観ロック＆レーステスト", "Go CAS Kilitleme ve Yarış Testleri"),
                        "owners": ["backend"],
                        "state": "active",
                        "note": Self.t("12/12 单元测试通过，正在跑 32 并发压测", "12/12 單元測試通過，正在執行 32 並行壓測", "12/12 unit tests passing; running 32-goroutine race test", "12/12 単体テスト通過、32 並行テスト実行中", "12/12 birim testi geçti; 32 goroutine'li yarış testi çalışıyor")
                    ],
                    [
                        "id": "ws-ios",
                        "title": Self.t("iOS DraftStore 三路合并", "iOS DraftStore 三路合併", "iOS DraftStore 3-Way Merge", "iOS DraftStore 3-way マージ", "iOS DraftStore 3 Yönlü Birleştirme"),
                        "owners": ["ios-ui"],
                        "state": "active",
                        "note": Self.t("合并逻辑已接入，正在优化暗黑对比度", "合併邏輯已接入，正在優化深色模式對比度", "Merge wired; polishing dark-mode banner contrast", "マージ実装済み、ダークモード調整中", "Birleştirme bağlandı; koyu mod çubuk kontrastı iyileştiriliyor")
                    ],
                    [
                        "id": "ws-verify",
                        "title": Self.t("双端交叉审查与门禁", "雙端交叉審查與品質把關", "Cross-Review & Gate Check", "クロスレビュー＆品質ゲート", "Çapraz İnceleme ve Kalite Kapısı"),
                        "owners": ["verifier"],
                        "state": "done",
                        "note": Self.t("Go 补丁已审校通过", "Go 補丁已審查通過", "Go patch verified clean", "Go パッチ監査完了", "Go yaması temiz doğrulandı")
                    ]
                ],
                "threads": [
                    [
                        "id": "t-cas-protocol",
                        "title": Self.t("协议与服务端 CAS", "協定與伺服器端 CAS", "Gateway CAS Protocol", "ゲートウェイ楽観ロック", "Gateway CAS Protokolü"),
                        "goal": Self.t("乐观锁版本校验与 409 快照", "樂觀鎖版本驗證與 409 快照", "Optimistic versioning + 409 snapshots", "バージョン検証と 409 スナップショット", "İyimser sürümleme + 409 anlık görüntüleri"),
                        "now": Self.t("运行 -race 并发测试", "執行 -race 並行測試", "Running -race stress suite", "-race 負荷テスト実行中", "-race stres paketi çalışıyor"),
                        "state": "active",
                        "workstreams": ["ws-backend", "ws-verify"],
                        "attention": []
                    ],
                    [
                        "id": "t-ios-merge",
                        "title": Self.t("iOS 三路合并体验", "iOS 三路合併體驗", "iOS 3-Way Merge UX", "iOS 3-way マージ UX", "iOS 3 Yönlü Birleştirme UX"),
                        "goal": Self.t("本地持久化防闪退丢稿", "本機持久化防止閃退遺失草稿", "Crash-safe local draft persistence", "クラッシュ耐性のある下書き永続化", "Çökme güvenli yerel taslak kalıcılığı"),
                        "now": Self.t("完善暗黑模式冲突横幅", "完善深色模式衝突橫幅", "Polishing dark-mode conflict banner", "ダークモード競合バナー仕上げ中", "Koyu mod çakışma çubuğu iyileştiriliyor"),
                        "state": "active",
                        "workstreams": ["ws-ios"],
                        "attention": []
                    ]
                ],
                "now": [
                    "backend": Self.t("go test -race ./internal/proxy/...", "go test -race ./internal/proxy/...", "go test -race ./internal/proxy/...", "go test -race ./internal/proxy/...", "go test -race ./internal/proxy/..."),
                    "ios-ui": Self.t("编辑 DraftStore.swift", "編輯 DraftStore.swift", "Editing DraftStore.swift", "DraftStore.swift を編集中", "DraftStore.swift düzenleniyor")
                ],
                "milestones": [
                    ["id": "m1", "text": Self.t("服务端 /api/v1/drafts CAS 协议落地并通过交叉审计", "伺服器端 /api/v1/drafts CAS 協定落地並通過交叉稽核", "Server /api/v1/drafts CAS landed & cross-reviewed", "サーバー側 /api/v1/drafts CAS 実装＆監査通過", "Sunucu /api/v1/drafts CAS tamamlandı ve çapraz incelendi")],
                    ["id": "m2", "text": Self.t("iOS DraftStore 本地持久化与三路合并引擎接入", "iOS DraftStore 本機持久化與三路合併引擎接入", "iOS DraftStore persistence & 3-way merge wired", "iOS DraftStore 永続化と 3-way マージ接続完了", "iOS DraftStore kalıcılığı ve 3 yönlü birleştirme bağlandı")]
                ],
                "risks": []
            ]
        ]
    }

    private static var salesCSV: String {
        Self.t(
            """
            quarter,region,revenue_wan,orders,avg_ticket_yuan,yoy_growth
            2026-Q1,华东区,240,1820,1318,+14.2%
            2026-Q1,华南区,195,1510,1291,+11.8%
            2026-Q1,华北区,162,1290,1255,+9.4%
            2026-Q2,华东区,288,2140,1345,+20.0%
            2026-Q2,华南区,224,1705,1313,+14.9%
            2026-Q2,华北区,175,1380,1268,+8.0%
            2026-Q3,华东区,356,2590,1374,+23.6%
            2026-Q3,华南区,271,2030,1334,+21.0%
            2026-Q3,华北区,209,1610,1298,+19.4%
            """,
            """
            quarter,region,revenue_wan,orders,avg_ticket_ntd,yoy_growth
            2026-Q1,北部區,240,1820,1318,+14.2%
            2026-Q1,中部區,195,1510,1291,+11.8%
            2026-Q1,南部區,162,1290,1255,+9.4%
            2026-Q2,北部區,288,2140,1345,+20.0%
            2026-Q2,中部區,224,1705,1313,+14.9%
            2026-Q2,南部區,175,1380,1268,+8.0%
            2026-Q3,北部區,356,2590,1374,+23.6%
            2026-Q3,中部區,271,2030,1334,+21.0%
            2026-Q3,南部區,209,1610,1298,+19.4%
            """,
            """
            quarter,region,revenue_k_usd,orders,avg_order_usd,yoy_growth
            2026-Q1,West Coast,240,1820,1318,+14.2%
            2026-Q1,East Coast,195,1510,1291,+11.8%
            2026-Q1,Central,162,1290,1255,+9.4%
            2026-Q2,West Coast,288,2140,1345,+20.0%
            2026-Q2,East Coast,224,1705,1313,+14.9%
            2026-Q2,Central,175,1380,1268,+8.0%
            2026-Q3,West Coast,356,2590,1374,+23.6%
            2026-Q3,East Coast,271,2030,1334,+21.0%
            2026-Q3,Central,209,1610,1298,+19.4%
            """,
            """
            quarter,region,revenue_m_jpy,orders,avg_order_jpy,yoy_growth
            2026-Q1,関東エリア,240,1820,13180,+14.2%
            2026-Q1,関西エリア,195,1510,12910,+11.8%
            2026-Q1,中部エリア,162,1290,12550,+9.4%
            2026-Q2,関東エリア,288,2140,13450,+20.0%
            2026-Q2,関西エリア,224,1705,13130,+14.9%
            2026-Q2,中部エリア,175,1380,12680,+8.0%
            2026-Q3,関東エリア,356,2590,13740,+23.6%
            2026-Q3,関西エリア,271,2030,13340,+21.0%
            2026-Q3,中部エリア,209,1610,12980,+19.4%
            """,
            """
            quarter,region,revenue_k_usd,orders,avg_order_usd,yoy_growth
            2026-Q1,Marmara,240,1820,1318,+14.2%
            2026-Q1,Ege,195,1510,1291,+11.8%
            2026-Q1,Anadolu,162,1290,1255,+9.4%
            2026-Q2,Marmara,288,2140,1345,+20.0%
            2026-Q2,Ege,224,1705,1313,+14.9%
            2026-Q2,Anadolu,175,1380,1268,+8.0%
            2026-Q3,Marmara,356,2590,1374,+23.6%
            2026-Q3,Ege,271,2030,1334,+21.0%
            2026-Q3,Anadolu,209,1610,1298,+19.4%
            """
        )
    }

    private static var meetingNotes: String {
        Self.t(
            """
            # Q3 经营分析闭门会纪要

            - **日期**：2026-10-12 14:00 - 15:30
            - **参会人**：张总（华东）、李总（华南）、陈敏（华北）、周敏（财务）

            ## 核心结论
            1. **华东大客户续约率突破 94%**，政企定制版套餐拉升客单价 4.2%。
            2. **华南渠道合作伙伴贡献占比提升至 38%**，但交付实施人力出现阶段性排期紧张。
            3. **华北 Q3 末集中落地 2 家能源集团项目**，带动 Q3 同比反超预期。

            ## Q4 重点动作
            - 启动华南区域实施团队扩编与自动化部署模板下沉。
            - 11 月底前输出年度续费分层折扣手册。
            """,
            """
            # Q3 營運分析閉門會議紀錄

            - **日期**：2026-10-12 14:00 - 15:30
            - **與會人員**：張總（北部）、李總（中部）、陳敏（南部）、周敏（財務）

            ## 核心結論
            1. **北部大型企業續約率突破 94%**，企業客製化方案拉升客單價 4.2%。
            2. **中部通路合作夥伴貢獻佔比提升至 38%**，但導入交付人力出現階段性排程吃緊。
            3. **南部 Q3 末集中落地 2 家能源集團專案**，帶動 Q3 年增表現優於預期。

            ## Q4 重點行動
            - 啟動中部區域導入團隊擴編並普及自動化部署範本。
            - 11 月底前輸出年度續約分級折扣手冊。
            """,
            """
            # Q3 Business Review Notes

            - **Date**: 2026-10-12 14:00 - 15:30
            - **Attendees**: Alex (West), Maya (East), Sam (Central), Jordan (Finance)

            ## Key Takeaways
            1. **West Coast enterprise net renewal reached 94%**, lifting average contract value by +4.2%.
            2. **East Coast partner channel share grew to 38%**, creating near-term onboarding bandwidth pressure.
            3. **Central closed two energy enterprise deals late in Q3**, pushing YoY growth ahead of forecast.

            ## Q4 Action Items
            - Expand East Coast solutions engineering capacity with automated deployment templates.
            - Publish tiered annual renewal guidelines before November 30.
            """,
            """
            # Q3 経営レビュー議事録

            - **日時**：2026-10-12 14:00 - 15:30
            - **参加者**：佐藤（関東）、鈴木（関西）、高橋（中部）、田中（財務）

            ## 主な結論
            1. **関東エンタープライズ継続率が 94% を突破**、平均契約単価を +4.2% 押し上げ。
            2. **関西パートナー経由比率が 38% に拡大**、導入支援エンジニアの稼働が逼迫。
            3. **中部は Q3 末にエネルギー系大型案件 2 件を成約**、前年比成長率が予想を上回る。

            ## Q4 重点アクション
            - 関西導入チームの増員と自動デプロイテンプレートの横展開を開始。
            - 11 月末までに年間更新ティア別割引ガイドラインを公開。
            """,
            """
            # Q3 İş Değerlendirme Toplantı Notları

            - **Tarih**: 2026-10-12 14:00 - 15:30
            - **Katılımcılar**: Kerem (Marmara), Zeynep (Ege), Emre (Anadolu), Deniz (Finans)

            ## Temel Çıkarımlar
            1. **Marmara kurumsal yenileme oranı %94'e ulaştı**, ortalama sözleşme değerini +%4,2 artırdı.
            2. **Ege iş ortağı kanalı payı %38'e yükseldi**, ancak kısa vadede kurulum ekibi kapasitesinde sıkışma yarattı.
            3. **Anadolu Q3 sonunda iki büyük enerji projesi kapattı**, yıllık büyümeyi hedefin üzerine taşıdı.

            ## Q4 Eylem Maddeleri
            - Otomatik dağıtım şablonlarıyla Ege çözüm mühendisliği ekibini genişlet.
            - 30 Kasım'dan önce kademeli yıllık yenileme indirim rehberini yayımla.
            """
        )
    }

    private static var planMarkdown: String {
        Self.t(
            """
            # 官网边缘缓存与首页 SSR 重构实施方案

            > [!IMPORTANT]
            > 本次改造保持旧版静态包 100% 在线兜底，所有灰度流量均通过 Edge Worker 按 Cookie 哈希切流，发现 P95 LCP 超标或 5xx 升高可在 5 秒内自动熔断回滚。

            ## 一、线上实测基线与目标指标

            | 观测指标 | 当前基线（近 7 天 P75） | 目标验收值 |
            | --- | ---: | ---: |
            | 首页 LCP | `2.64 s` | **`< 1.20 s`** |
            | 首屏关键 JS | `184 KB gzip` | **`< 95 KB gzip`** |
            | 边缘缓存命中率 | `61.4%` | **`>= 92.0%`** |
            | 异常回滚耗时 | 手动切流 ~8 min | **`< 5 s` 自动回退** |

            ## 二、分模块改动清单

            ### 1. Edge Worker 灰度路由层
            - **[MODIFY] `worker/edge_router.ts`**：实现 `10% → 50% → 100%` 确定性灰度桶分配，注入 `X-Mgy-Variant` 响应头便于观测。
            - **[NEW] `worker/circuit_breaker.ts`**：采样边缘 5xx 比率与 TTFB，超阈值自动将流量切回静态源站。

            ### 2. Next.js 16 App Router 流式渲染
            - **[MODIFY] `web/app/page.tsx`**：将 Hero 与实时特性对比拆分为独立 Server Component，开启 `revalidate = 60` 边缘 ISR。
            - **[MODIFY] `web/next.config.ts`**：剔除非首屏多语言包与冗余字体预载，压缩核心包至 `< 95 KB gzip`。

            > [!CAUTION]
            > 切流前务必核对 CDN 缓存键包含 `Accept-Language`（`zh` / `en` / `ja`），避免跨语种 HTML 互相污染缓存。

            ## 三、Verification Plan（验证与验收）
            1. **自动化回归**：执行 `pnpm build && pnpm test:e2e`，验证三语首屏零 Hydration Warning。
            2. **灰度实测**：放量 10% 观察 30 分钟 Prometheus Web Vitals（`LCP < 1.2s`、`5xx < 0.1%`）后再推全量。
            """,
            """
            # 官網邊緣快取與首頁 SSR 重構執行方案

            > [!IMPORTANT]
            > 本次改造保留舊版靜態資源包 100% 線上備援，所有金絲雀流量均透過 Edge Worker 依 Cookie 雜湊切流，偵測到 P95 LCP 超標或 5xx 升高可在 5 秒內自動熔斷回滾。

            ## 一、線上實測基線與目標指標

            | 觀測指標 | 目前基線（近 7 天 P75） | 目標驗收值 |
            | --- | ---: | ---: |
            | 首頁 LCP | `2.64 s` | **`< 1.20 s`** |
            | 首屏關鍵 JS | `184 KB gzip` | **`< 95 KB gzip`** |
            | 邊緣快取命中率 | `61.4%` | **`>= 92.0%`** |
            | 異常回滾耗時 | 手動切流 ~8 min | **`< 5 s` 自動回退** |

            ## 二、分模組改動清單

            ### 1. Edge Worker 金絲雀路由層
            - **[MODIFY] `worker/edge_router.ts`**：實作 `10% → 50% → 100%` 確定性金絲雀分桶配置，注入 `X-Mgy-Variant` 回應標頭便於觀測。
            - **[NEW] `worker/circuit_breaker.ts`**：採樣邊緣 5xx 比率與 TTFB，超過門檻自動將流量切回靜態源站。

            ### 2. Next.js 16 App Router 串流渲染
            - **[MODIFY] `web/app/page.tsx`**：將 Hero 與即時特性比較拆分為獨立 Server Component，開啟 `revalidate = 60` 邊緣 ISR。
            - **[MODIFY] `web/next.config.ts`**：剔除非首屏多語系套件與冗餘字體預載，壓縮核心套件至 `< 95 KB gzip`。

            > [!CAUTION]
            > 切流前務必核對 CDN 快取鍵包含 `Accept-Language`（`zh` / `en` / `ja`），避免跨語系 HTML 互相污染快取。

            ## 三、Verification Plan（驗證與驗收）
            1. **自動化迴歸**：執行 `pnpm build && pnpm test:e2e`，驗證各語系首屏零 Hydration Warning。
            2. **金絲雀實測**：切流 10% 觀察 30 分鐘 Prometheus Web Vitals（`LCP < 1.2s`、`5xx < 0.1%`）後再推全量。
            """,
            """
            # Edge SSR & Canary Caching Implementation Plan

            > [!IMPORTANT]
            > The legacy static bundle stays warm as a 100% fallback. Canary buckets route deterministically via Edge Worker cookie hashing with automated 5-second circuit-breaker rollback.

            ## 1. Baseline Metrics & Acceptance Gates

            | Metric | Current 7d P75 | Target Gate |
            | --- | ---: | ---: |
            | Home LCP | `2.64 s` | **`< 1.20 s`** |
            | Critical JS | `184 KB gzip` | **`< 95 KB gzip`** |
            | Edge Cache Hit Ratio | `61.4%` | **`>= 92.0%`** |
            | Rollback Time | Manual ~8 min | **`< 5 s` auto-revert** |

            ## 2. Proposed Changes

            ### Edge Worker Routing Layer
            - **[MODIFY] `worker/edge_router.ts`**: Deterministic `10% → 50% → 100%` canary routing with `X-Mgy-Variant` telemetry headers.
            - **[NEW] `worker/circuit_breaker.ts`**: Auto-reverts traffic to static origin if 5xx > 0.2% or P95 LCP > 1.8s.

            ### Next.js 16 Streaming SSR
            - **[MODIFY] `web/app/page.tsx`**: Split Hero and live feature matrix into streaming Server Components with `revalidate = 60` ISR.
            - **[MODIFY] `web/next.config.ts`**: Trim off-fold locale bundles to keep critical JS under `95 KB gzip`.

            > [!CAUTION]
            > Ensure the CDN cache key varies by `Accept-Language` (`en` / `ja` / `zh`) before shifting traffic so localized HTML never collides in edge cache.

            ## 3. Verification Plan
            1. **Automated Suite**: Run `pnpm build && pnpm test:e2e` across all 3 locales with zero hydration warnings.
            2. **Canary Soak**: Hold 10% traffic for 30 minutes while verifying Prometheus Web Vitals (`LCP < 1.2s`, `5xx < 0.1%`) before full promotion.
            """,
            """
            # Edge SSR・カナリアキャッシュ刷新 実装計画書

            > [!IMPORTANT]
            > 現行の静的バンドルは 100% フォールバック待機させたまま、Edge Worker の Cookie ハッシュで段階切替します。P95 LCP 悪化や 5xx 増加時は 5 秒以内に自動ロールバックします。

            ## 1. 現行実測ベースラインと目標ゲート

            | 観測指標 | 現行 7 日間 P75 | 目標受け入れ基準 |
            | --- | ---: | ---: |
            | トップ LCP | `2.64 s` | **`< 1.20 s`** |
            | 初期 JS 容量 | `184 KB gzip` | **`< 95 KB gzip`** |
            | エッジキャッシュヒット率 | `61.4%` | **`>= 92.0%`** |
            | 異常時ロールバック | 手動 約8分 | **`< 5 s` 自動復帰** |

            ## 2. モジュール別変更計画

            ### Edge Worker ルーティング層
            - **[MODIFY] `worker/edge_router.ts`**：`10% → 50% → 100%` の決定的カナリア振り分けと `X-Mgy-Variant` 計測ヘッダを追加。
            - **[NEW] `worker/circuit_breaker.ts`**：5xx > 0.2% または P95 LCP > 1.8s を検知した際、5 秒以内に静的オリジンへ自動切替。

            ### Next.js 16 ストリーミング SSR
            - **[MODIFY] `web/app/page.tsx`**：Hero と機能比較を Server Component 分離し、`revalidate = 60` のエッジ ISR を適用。
            - **[MODIFY] `web/next.config.ts`**：初期バンドルから非表示ロケールを除外し `95 KB gzip` 未満を維持。

            > [!CAUTION]
            > 配信開始前に CDN キャッシュキーへ `Accept-Language`（`ja` / `en` / `zh`）を含め、多言語 HTML のキャッシュ混在を防止してください。

            ## 3. 検証計画（Verification Plan）
            1. **自動テスト**：`pnpm build && pnpm test:e2e` を 3 言語で実行し Hydration 警告ゼロを確認。
            2. **カナリア監視**：10% 配信を 30 分継続し Prometheus で `LCP < 1.2s`・`5xx < 0.1%` を確認後に全量切替。
            """,
            """
            # Edge SSR ve Canary Önbellek Uygulama Planı

            > [!IMPORTANT]
            > Mevcut statik paket %100 yedek olarak sıcak tutulur. Canary dilimleri Edge Worker çerez özetiyle deterministik yönlendirilir; P95 LCP aşımı veya 5xx artışında 5 saniye içinde otomatik geri alma devreye girer.

            ## 1. Baz Metrikler ve Kabul Kapıları

            | Metrik | Mevcut 7g P75 | Hedef Kapı |
            | --- | ---: | ---: |
            | Ana Sayfa LCP | `2.64 s` | **`< 1.20 s`** |
            | Kritik JS | `184 KB gzip` | **`< 95 KB gzip`** |
            | Edge Önbellek İsabeti | `%61,4` | **`>= %92,0`** |
            | Geri Alma Süresi | Manuel ~8 dk | **`< 5 s` otomatik geri alma** |

            ## 2. Önerilen Değişiklikler

            ### Edge Worker Yönlendirme Katmanı
            - **[MODIFY] `worker/edge_router.ts`**: `X-Mgy-Variant` telemetri başlıklarıyla deterministik `%10 → %50 → %100` canary yönlendirmesi.
            - **[NEW] `worker/circuit_breaker.ts`**: 5xx > %0,2 veya P95 LCP > 1.8s olduğunda trafiği otomatik olarak statik kaynağa geri döndürür.

            ### Next.js 16 Akışlı SSR
            - **[MODIFY] `web/app/page.tsx`**: Hero ve canlı özellik matrisini `revalidate = 60` ISR ile akışlı Server Component'lara ayırır.
            - **[MODIFY] `web/next.config.ts`**: Kritik JS boyutunu `95 KB gzip` altında tutmak için ilk ekran dışı dil paketlerini kırpar.

            > [!CAUTION]
            > Trafik geçişinden önce CDN önbellek anahtarının `Accept-Language` (`tr` / `en` / `ja` / `zh`) başlığına göre ayrıştığını doğrulayın; aksi halde yerelleştirilmiş HTML önbellekte çakışabilir.

            ## 3. Doğrulama Planı
            1. **Otomatik Test Paketi**: Tüm dillerde sıfır Hydration uyarısıyla `pnpm build && pnpm test:e2e` çalıştır.
            2. **Canary İzleme**: Tam geçiş öncesi 30 dakika boyunca %10 trafikte Prometheus Web Vitals (`LCP < 1.2s`, `5xx < %0,1`) doğrulaması yap.
            """
        )
    }

    private static var notebookJSON: String {
        let heading = Self.t("# 带交易成本的多资产 Kelly 仓位模拟", "# 含交易成本的多資產 Kelly 倉位模擬", "# Multi-Asset Kelly Allocation with Transaction Costs", "# 取引コスト込みマルチアセット・ケリー配分シミュレーション", "# İşlem Maliyetli Çoklu Varlık Kelly Dağılımı")
        let desc = Self.t(
            "测试不同缩放因子 $\\\\gamma \\\\in \\\\{0.25, 0.5, 1.0\\\\}$ 下的净值曲线与最大回撤。",
            "測試不同縮放因子 $\\\\gamma \\\\in \\\\{0.25, 0.5, 1.0\\\\}$ 下的淨值曲線與最大回撤。",
            "Simulate equity curves and max drawdown across fractional Kelly scalars $\\\\gamma \\\\in \\\\{0.25, 0.5, 1.0\\\\}$.",
            "スケーリング係数 $\\\\gamma \\\\in \\\\{0.25, 0.5, 1.0\\\\}$ ごとの資産推移と最大ドローダウンを比較。",
            "Kısmi Kelly katsayıları $\\\\gamma \\\\in \\\\{0.25, 0.5, 1.0\\\\}$ için özsermaye eğrilerini ve maksimum düşüşü simüle eder."
        )
        return """
        {
          "nbformat": 4,
          "nbformat_minor": 5,
          "metadata": {
            "kernelspec": { "display_name": "Python 3.12 (quant)", "language": "python", "name": "python3" },
            "language_info": { "name": "python", "version": "3.12.4" }
          },
          "cells": [
            {
              "cell_type": "markdown",
              "metadata": {},
              "source": [
                "\(heading)\\n",
                "\(desc)"
              ]
            },
            {
              "cell_type": "code",
              "execution_count": 1,
              "metadata": {},
              "outputs": [
                {
                  "name": "stdout",
                  "output_type": "stream",
                  "text": [
                    "gamma=0.25 -> CAGR: 11.2% | MaxDD: -7.4% | Sharpe: 1.62\\n",
                    "gamma=0.50 -> CAGR: 18.6% | MaxDD: -15.9% | Sharpe: 1.61\\n",
                    "gamma=1.00 -> CAGR: 24.8% | MaxDD: -34.2% | Sharpe: 1.48\\n"
                  ]
                }
              ],
              "source": [
                "import numpy as np\\n",
                "for gamma in [0.25, 0.5, 1.0]:\\n",
                "    print(f'gamma={gamma:.2f} evaluated')"
              ]
            }
          ]
        }
        """
    }

    private static func salesChartPNG() -> Data {
        let size = CGSize(width: 960, height: 540)
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        let renderer = UIGraphicsImageRenderer(size: size, format: format)
        let img = renderer.image { ctx in
            let cg = ctx.cgContext
            UIColor.white.setFill()
            cg.fill(CGRect(origin: .zero, size: size))

            let titleAttrs: [NSAttributedString.Key: Any] = [
                .font: UIFont.boldSystemFont(ofSize: 28),
                .foregroundColor: UIColor(white: 0.12, alpha: 1)
            ]
            Self.t("2026 Q1 - Q3 各区域销售额趋势（万元）", "2026 Q1 - Q3 各區域銷售額趨勢（萬元）", "2026 Q1 - Q3 Regional Revenue ($K USD)", "2026 Q1 - Q3 エリア別売上推移（百万円）", "2026 Q1-Q3 Bölgesel Gelir ($K)").draw(at: CGPoint(x: 48, y: 34), withAttributes: titleAttrs)

            let quarters = ["Q1", "Q2", "Q3"]
            let east: [CGFloat] = [240, 288, 356]
            let south: [CGFloat] = [195, 224, 271]
            let north: [CGFloat] = [162, 175, 209]
            let colors = [
                UIColor(red: 0.18, green: 0.45, blue: 0.92, alpha: 1),
                UIColor(red: 0.16, green: 0.69, blue: 0.56, alpha: 1),
                UIColor(red: 0.96, green: 0.60, blue: 0.18, alpha: 1)
            ]

            let chartRect = CGRect(x: 72, y: 112, width: 820, height: 340)
            cg.setStrokeColor(UIColor(white: 0.9, alpha: 1).cgColor)
            cg.setLineWidth(1)
            for step in 0...4 {
                let y = chartRect.maxY - chartRect.height * CGFloat(step) / 4.0
                cg.move(to: CGPoint(x: chartRect.minX, y: y))
                cg.addLine(to: CGPoint(x: chartRect.maxX, y: y))
                cg.strokePath()
                let label = "\(step * 100)"
                label.draw(
                    at: CGPoint(x: 24, y: y - 10),
                    withAttributes: [.font: UIFont.systemFont(ofSize: 15), .foregroundColor: UIColor.gray]
                )
            }

            let groupW = chartRect.width / CGFloat(quarters.count)
            for (idx, q) in quarters.enumerated() {
                let vals = [east[idx], south[idx], north[idx]]
                let barW: CGFloat = 46
                let startX = chartRect.minX + groupW * CGFloat(idx) + (groupW - barW * 3 - 20) / 2
                for (b, val) in vals.enumerated() {
                    let h = chartRect.height * (val / 400.0)
                    let r = CGRect(x: startX + CGFloat(b) * (barW + 10), y: chartRect.maxY - h, width: barW, height: h)
                    colors[b].setFill()
                    UIBezierPath(roundedRect: r, cornerRadius: 6).fill()
                    "\(Int(val))".draw(
                        at: CGPoint(x: r.minX + 8, y: r.minY - 22),
                        withAttributes: [.font: UIFont.boldSystemFont(ofSize: 14), .foregroundColor: UIColor.darkGray]
                    )
                }
                q.draw(
                    at: CGPoint(x: chartRect.minX + groupW * CGFloat(idx) + groupW / 2 - 14, y: chartRect.maxY + 14),
                    withAttributes: [.font: UIFont.boldSystemFont(ofSize: 18), .foregroundColor: UIColor.darkGray]
                )
            }

            let legends = [Self.t("华东区", "北部區", "West", "関東", "Marmara"), Self.t("华南区", "中部區", "East", "関西", "Ege"), Self.t("华北区", "南部區", "Central", "中部", "Anadolu")]
            for (idx, title) in legends.enumerated() {
                let lx = 600 + CGFloat(idx) * 105
                colors[idx].setFill()
                UIBezierPath(roundedRect: CGRect(x: lx, y: 40, width: 16, height: 16), cornerRadius: 4).fill()
                title.draw(at: CGPoint(x: lx + 22, y: 38), withAttributes: [.font: UIFont.systemFont(ofSize: 16), .foregroundColor: UIColor.darkGray])
            }
        }
        return img.pngData() ?? Data()
    }

    private static func invoiceJPEG(
        title: String,
        shop: String,
        items: [(String, String)],
        total: String,
        no: String
    ) -> Data {
        let size = CGSize(width: 720, height: 480)
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        let renderer = UIGraphicsImageRenderer(size: size, format: format)
        let img = renderer.image { ctx in
            let cg = ctx.cgContext
            UIColor(red: 0.99, green: 0.98, blue: 0.95, alpha: 1).setFill()
            cg.fill(CGRect(origin: .zero, size: size))

            let border = CGRect(x: 24, y: 24, width: size.width - 48, height: size.height - 48)
            UIColor(red: 0.72, green: 0.24, blue: 0.22, alpha: 0.85).setStroke()
            let path = UIBezierPath(roundedRect: border, cornerRadius: 10)
            path.lineWidth = 3
            path.stroke()

            title.draw(
                at: CGPoint(x: 48, y: 48),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 26), .foregroundColor: UIColor(red: 0.72, green: 0.2, blue: 0.18, alpha: 1)]
            )
            no.draw(
                at: CGPoint(x: 470, y: 54),
                withAttributes: [.font: UIFont.monospacedSystemFont(ofSize: 16, weight: .semibold), .foregroundColor: UIColor.darkGray]
            )
            Self.t("销方：\(shop)", "開立商戶：\(shop)", "Merchant: \(shop)", "発行元：\(shop)", "Satıcı: \(shop)").draw(
                at: CGPoint(x: 48, y: 102),
                withAttributes: [.font: UIFont.systemFont(ofSize: 20), .foregroundColor: UIColor.black]
            )

            cg.setStrokeColor(UIColor(white: 0.8, alpha: 1).cgColor)
            cg.move(to: CGPoint(x: 48, y: 144))
            cg.addLine(to: CGPoint(x: size.width - 48, y: 144))
            cg.strokePath()

            for (i, (itemName, price)) in items.enumerated() {
                let y = CGFloat(168 + i * 44)
                itemName.draw(at: CGPoint(x: 52, y: y), withAttributes: [.font: UIFont.systemFont(ofSize: 19), .foregroundColor: UIColor.darkGray])
                price.draw(at: CGPoint(x: 560, y: y), withAttributes: [.font: UIFont.monospacedSystemFont(ofSize: 19, weight: .medium), .foregroundColor: UIColor.black])
            }

            cg.move(to: CGPoint(x: 48, y: 344))
            cg.addLine(to: CGPoint(x: size.width - 48, y: 344))
            cg.strokePath()

            Self.t("价税合计：\(total)", "含稅總計：\(total)", "Total (incl. tax): \(total)", "税込合計：\(total)", "Toplam (KDV dahil): \(total)").draw(
                at: CGPoint(x: 48, y: 372),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 26), .foregroundColor: UIColor(red: 0.72, green: 0.2, blue: 0.18, alpha: 1)]
            )

            // Receipt verification stamp
            let stampRect = CGRect(x: 520, y: 332, width: 120, height: 84)
            UIColor(red: 0.82, green: 0.18, blue: 0.18, alpha: 0.7).setStroke()
            let oval = UIBezierPath(ovalIn: stampRect)
            oval.lineWidth = 3
            oval.stroke()
            Self.t("发票专用章", "發票專用章", "VERIFIED", "領収済", "ONAYLI").draw(
                at: CGPoint(x: 536, y: 363),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 16), .foregroundColor: UIColor(red: 0.82, green: 0.18, blue: 0.18, alpha: 0.8)]
            )
        }
        return img.jpegData(compressionQuality: 0.88) ?? Data()
    }

    private static func reportPDF(chartPNG: Data) -> Data {
        let bounds = CGRect(x: 0, y: 0, width: 612, height: 792)
        let renderer = UIGraphicsPDFRenderer(bounds: bounds)
        let chartImg = UIImage(data: chartPNG)

        return renderer.pdfData { ctx in
            // Page 1: Cover
            ctx.beginPage()
            UIColor(red: 0.10, green: 0.16, blue: 0.30, alpha: 1).setFill()
            ctx.cgContext.fill(CGRect(x: 0, y: 0, width: 612, height: 220))
            Self.t("2026 Q3 季度销售经营分析报告", "2026 Q3 季度銷售營運分析報告", "2026 Q3 Sales Performance Report", "2026 Q3 四半期売上パフォーマンス報告書", "2026 Q3 Satış Performans Raporu").draw(
                at: CGPoint(x: 48, y: 78),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 28), .foregroundColor: UIColor.white]
            )
            Self.t("编制部门：数据分析台  |  报告周期：2026.07 - 2026.09", "編製部門：資料分析中心  |  報告週期：2026.07 - 2026.09", "Prepared by Analytics Hub  |  Period: Jul – Sep 2026", "作成：データ分析ハブ  |  対象期間：2026.07 - 2026.09", "Veri Analiz Merkezi  |  Dönem: Tem – Eyl 2026").draw(
                at: CGPoint(x: 48, y: 126),
                withAttributes: [.font: UIFont.systemFont(ofSize: 15), .foregroundColor: UIColor(white: 0.86, alpha: 1)]
            )
            Self.t(
                """
                执行摘要：

                • 全公司 Q3 总体营收 836 万元，环比 Q2（687 万）增长 +21.7%。
                • 华东大区大客户续约率达到 94%，拉动综合客单价提升 4.2%。
                • 华南渠道合作伙伴贡献占比达到 38%，需于 Q4 扩充交付实施力量。
                • 华北受能源集团项目集中验收带动，Q3 同比增长实现反超。
                """,
                """
                執行摘要：

                • 全公司 Q3 總體營收 836 萬元，較 Q2（687 萬）季增 +21.7%。
                • 北部區域大型客戶續約率達 94%，帶動綜合客單價提升 4.2%。
                • 中部通路合作夥伴貢獻佔比達 38%，需於 Q4 擴充交付導入人力。
                • 南部受能源集團專案集中驗收帶動，Q3 年增表現反超預期。
                """,
                """
                Executive Summary:

                • Total Q3 revenue reached $836K, up +21.7% QoQ vs. Q2 ($687K).
                • West Coast enterprise renewal hit 94%, lifting ACV by +4.2%.
                • East Coast partner channel share reached 38%, motivating Q4 onboarding hires.
                • Central exceeded forecast following two late-quarter energy rollouts.
                """,
                """
                エグゼクティブサマリー：

                • 全社 Q3 売上は 836 百万円、Q2（687 百万円）比で +21.7% 成長。
                • 関東エリアの大口継続率が 94% に達し、平均単価 +4.2% に寄与。
                • 関西パートナー経由比率が 38% へ伸長、Q4 の導入体制拡充が必要。
                • 中部は四半期末の大型案件 2 件により計画を超過達成。
                """,
                """
                Yönetici Özeti:

                • Toplam Q3 geliri $836K'ya ulaşarak Q2'ye ($687K) göre +%21,7 çeyreklik artış gösterdi.
                • Marmara kurumsal yenileme oranı %94'e çıktı ve ortalama sözleşme değerini +%4,2 yükseltti.
                • Ege iş ortağı kanalı payı %38'e ulaştı; Q4 için kurulum mühendisi alımı planlandı.
                • Anadolu, çeyrek sonundaki iki büyük enerji projesiyle yıllık büyüme hedefini aştı.
                """
            ).draw(
                in: CGRect(x: 48, y: 268, width: 516, height: 420),
                withAttributes: [.font: UIFont.systemFont(ofSize: 16), .foregroundColor: UIColor.darkGray]
            )

            // Page 2: Visual Chart
            ctx.beginPage()
            Self.t("第二部分 · 区域业绩增长趋势图", "第二部分 · 區域業績成長趨勢圖", "Section 2 · Regional Revenue Trend", "第 2 部 · エリア別売上成長トレンド", "Bölüm 2 · Bölgesel Gelir Trendi").draw(
                at: CGPoint(x: 48, y: 54),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 22), .foregroundColor: UIColor.black]
            )
            if let chartImg {
                chartImg.draw(in: CGRect(x: 48, y: 112, width: 516, height: 290))
            }
            Self.t(
                "图表解读：三个大区均保持连续两个季度环比正增长，其中华东 Q3 单季营收达 356 万元，创历史新高；华南渠道放量显著。",
                "圖表解讀：三大區域均維持連續兩季季增正成長，其中北部區 Q3 單季營收達 356 萬元，創歷史新高；中部通路成長顯著。",
                "Takeaway: All three regions grew sequentially for two straight quarters, led by West Coast ($356K) at a new quarterly record.",
                "ポイント：全 3 エリアが 2 四半期連続で増収を達成。特に関東エリアは Q3 単体で 356 百万円と過去最高を更新しました。",
                "Özet: Üç bölgenin tamamı art arda iki çeyrek büyüdü; Marmara ($356K) yeni çeyrek rekoruna ulaştı."
            ).draw(
                in: CGRect(x: 48, y: 428, width: 516, height: 180),
                withAttributes: [.font: UIFont.systemFont(ofSize: 15), .foregroundColor: UIColor.darkGray]
            )

            // Page 3: Regional Breakdown
            ctx.beginPage()
            Self.t("第三部分 · 各区域关键经营指标明细", "第三部分 · 各區域關鍵營運指標明細", "Section 3 · Regional KPI Breakdown", "第 3 部 · エリア別主要 KPI 詳細", "Bölüm 3 · Bölgesel KPI Kırılımı").draw(
                at: CGPoint(x: 48, y: 54),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 22), .foregroundColor: UIColor.black]
            )
            Self.t(
                """
                1. 华东区：Q3 营收 356 万，订单数 2,590 单，客单价 ¥1,374（最高）。
                2. 华南区：Q3 营收 271 万，订单数 2,030 单，渠道贡献占比 38%。
                3. 华北区：Q3 营收 209 万，订单数 1,610 单，同比增速回升至 +19.4%。
                """,
                """
                1. 北部區：Q3 營收 356 萬，訂單數 2,590 筆，客單價 NT$1,374（最高）。
                2. 中部區：Q3 營收 271 萬，訂單數 2,030 筆，通路貢獻佔比 38%。
                3. 南部區：Q3 營收 209 萬，訂單數 1,610 筆，年增率回升至 +19.4%。
                """,
                """
                1. West Coast: $356K Q3 revenue, 2,590 orders, $1,374 ACV (highest).
                2. East Coast: $271K Q3 revenue, 2,030 orders, 38% partner contribution.
                3. Central: $209K Q3 revenue, 1,610 orders, YoY growth accelerating to +19.4%.
                """,
                """
                1. 関東エリア：Q3 売上 356 百万円、注文 2,590 件、平均単価 ¥13,740（最高）。
                2. 関西エリア：Q3 売上 271 百万円、注文 2,030 件、パートナー比率 38%。
                3. 中部エリア：Q3 売上 209 百万円、注文 1,610 件、前年比成長率 +19.4% へ加速。
                """,
                """
                1. Marmara: $356K Q3 geliri, 2.590 sipariş, $1.374 ortalama sepet (en yüksek).
                2. Ege: $271K Q3 geliri, 2.030 sipariş, %38 iş ortağı kanal katkısı.
                3. Anadolu: $209K Q3 geliri, 1.610 sipariş, yıllık büyüme +%19,4 seviyesine hızlandı.
                """
            ).draw(
                in: CGRect(x: 48, y: 112, width: 516, height: 320),
                withAttributes: [.font: UIFont.systemFont(ofSize: 16), .foregroundColor: UIColor.darkGray]
            )

            // Page 4: Q4 Action Plan
            ctx.beginPage()
            Self.t("第四部分 · Q4 行动建议与资源排期", "第四部分 · Q4 行動建議與資源排程", "Section 4 · Q4 Action Plan", "第 4 部 · Q4 アクションプラン", "Bölüm 4 · Q4 Eylem Planı").draw(
                at: CGPoint(x: 48, y: 54),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 22), .foregroundColor: UIColor.black]
            )
            Self.t(
                """
                • 11 月 15 日前完成华南 4 名专职交付工程师补充，缓解伙伴排期压力。
                • 11 月 30 日前发布《2027 年度大客户分层续约政策手册》。
                • 引入自动化对账仪表盘，压缩月结数据分析耗时 50%。
                """,
                """
                • 11 月 15 日前完成中部 4 名專職交付工程師擴編，緩解夥伴排程壓力。
                • 11 月 30 日前發布《2027 年度大型客戶分級續約政策手冊》。
                • 導入自動化對帳儀表板，壓縮月結資料分析耗時 50%。
                """,
                """
                • Hire 4 dedicated solutions engineers in the East region by November 15.
                • Finalize the 2027 tiered enterprise renewal playbook by November 30.
                • Roll out automated reconciliation dashboards to cut month-end reporting time by 50%.
                """,
                """
                • 11 月 15 日までに関西専任ソリューションエンジニア 4 名を増員し導入待ちを解消。
                • 11 月 30 日までに 2027 年度エンタープライズ継続ガイドラインを策定。
                • 自動照合ダッシュボードを導入し、月次レポート集計工数を 50% 削減。
                """,
                """
                • 15 Kasım'a kadar Ege bölgesi için 4 özel çözüm mühendisi işe al.
                • 30 Kasım'a kadar 2027 kademeli kurumsal yenileme rehberini tamamla.
                • Ay sonu raporlama süresini %50 kısaltmak için otomatik mutabakat panosunu devreye al.
                """
            ).draw(
                in: CGRect(x: 48, y: 112, width: 516, height: 320),
                withAttributes: [.font: UIFont.systemFont(ofSize: 16), .foregroundColor: UIColor.darkGray]
            )
        }
    }
}
