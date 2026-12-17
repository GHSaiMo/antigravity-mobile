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
        globalPermissionMode = "strict"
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

        let partA = Self.buildDemoConversationsPartA(now: now)
        let partB = Self.buildDemoConversationsPartB(now: now)

        conversations = [
            partA.c17CmdApproval,
            partA.c01Upload,
            partA.c12Swarm,
            partB.c13WorkflowApproval,
            partB.c05Redesign,
            partA.c11Workflow,
            partA.c10Turns,
            partA.c03Migration,
            partA.c02Login500,
            partA.c04Sales,
            partB.c14Running,
            partB.c06Invoice,
            partB.c15Overflow,
            partB.c07Python,
            partB.c16Notebook,
            partB.c08LoginStyle,
            partB.c09Chat,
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

}
